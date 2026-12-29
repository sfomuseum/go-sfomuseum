package gates

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sfomuseum/go-sfomuseum/v2/architecture"
	"github.com/sfomuseum/go-sfomuseum/v2/architecture/data"
)

// DATA_JSON is the filename of the embedded precompiled gates JSON data file.
const DATA_JSON string = "gates.json"

var lookup_table *sync.Map
var lookup_idx int64
var lookup_mu sync.Mutex

var lookup_init sync.Once
var lookup_init_err error

// GatesLookupFunc populates the package lookup table when invoked.
type GatesLookupFunc func(context.Context)

// GatesLookup implements architecture.Lookup backed by SFO Museum gate data.
type GatesLookup struct {
	architecture.Lookup
}

func init() {
	ctx := context.Background()
	architecture.RegisterLookup(ctx, "gates", NewLookup)

	lookup_idx = int64(0)
}

// NewLookup returns an architecture.Lookup instance backed by SFO Museum gate data.
// By default it loads precompiled embedded data from DATA_JSON (for example, "gates://").
// Supported URI host variants also include:
//
//	gates://github
//
// Loads remote data from https://raw.githubusercontent.com/sfomuseum/go-sfomuseum-architecture/main/data/gates.json.
//
//	gates://iterator?uri={URI}&source={SOURCE}
//
// Compiles data at runtime using a github.com/whosonfirst/go-whosonfirst/v5/iterate iterator.
func NewLookup(ctx context.Context, uri string) (architecture.Lookup, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	// Reminder: u.Scheme is used by the architecture.Lookup constructor

	switch u.Host {
	case "iterator":

		q := u.Query()

		iterator_uri := q.Get("uri")
		iterator_sources := q["source"]

		return NewLookupFromIterator(ctx, iterator_uri, iterator_sources...)

	case "github":

		data_url := fmt.Sprintf("https://raw.githubusercontent.com/sfomuseum/go-sfomuseum-architecture/main/data/%s", DATA_JSON)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, data_url, nil)

		if err != nil {
			return nil, fmt.Errorf("Failed to create request for remote data from Github, %w", err)
		}

		rsp, err := http.DefaultClient.Do(req)

		if err != nil {
			return nil, fmt.Errorf("Failed to load remote data from Github, %w", err)
		}

		if rsp.StatusCode != http.StatusOK {
			rsp.Body.Close()
			return nil, fmt.Errorf("Failed to load remote data from Github, status %d", rsp.StatusCode)
		}

		lookup_func := NewLookupFuncWithReader(ctx, rsp.Body)
		return NewLookupWithLookupFunc(ctx, lookup_func)

	default:

		fs := data.FS
		fh, err := fs.Open(DATA_JSON)

		if err != nil {
			return nil, fmt.Errorf("Failed to load local precompiled data, %w", err)
		}

		lookup_func := NewLookupFuncWithReader(ctx, fh)
		return NewLookupWithLookupFunc(ctx, lookup_func)
	}
}

// NewLookupFuncWithReader decodes JSON gate data from r (closing r immediately)
// and returns a GatesLookupFunc that populates the lookup table when invoked.
func NewLookupFuncWithReader(ctx context.Context, r io.ReadCloser) GatesLookupFunc {

	defer r.Close()

	var gates_list []*Gate

	dec := jsontext.NewDecoder(r)
	err := json.UnmarshalDecode(dec, &gates_list)

	if err != nil {

		lookup_func := func(ctx context.Context) {
			lookup_init_err = err
		}

		return lookup_func
	}

	return NewLookupFuncWithGates(ctx, gates_list)
}

// NewLookupFuncWithGates returns a GatesLookupFunc that populates the lookup table
// with gates_list when invoked.
func NewLookupFuncWithGates(ctx context.Context, gates_list []*Gate) GatesLookupFunc {

	lookup_func := func(ctx context.Context) {

		table := new(sync.Map)

		for _, data := range gates_list {

			select {
			case <-ctx.Done():
				lookup_init_err = ctx.Err()
				return
			default:
				// pass
			}

			appendData(ctx, table, data)
		}

		lookup_table = table
	}

	return lookup_func
}

// NewLookupWithLookupFunc returns an architecture.Lookup instance initialized once using lookup_func.
func NewLookupWithLookupFunc(ctx context.Context, lookup_func GatesLookupFunc) (architecture.Lookup, error) {

	fn := func() {
		lookup_func(ctx)
	}

	lookup_init.Do(fn)

	if lookup_init_err != nil {
		return nil, lookup_init_err
	}

	l := GatesLookup{}
	return &l, nil
}

// NewLookupFromIterator compiles gate data from iterator_sources using iterator_uri
// and returns an architecture.Lookup instance initialized with that data.
func NewLookupFromIterator(ctx context.Context, iterator_uri string, iterator_sources ...string) (architecture.Lookup, error) {

	gates_list, err := CompileGatesData(ctx, iterator_uri, iterator_sources...)

	if err != nil {
		return nil, fmt.Errorf("Failed to compile gates data, %w", err)
	}

	lookup_func := NewLookupFuncWithGates(ctx, gates_list)
	return NewLookupWithLookupFunc(ctx, lookup_func)
}

// Find returns all *Gate records matching code, sorted by inception and cessation dates.
func (l *GatesLookup) Find(ctx context.Context, code string) ([]any, error) {

	pointers, ok := lookup_table.Load(code)

	if !ok {
		return nil, fmt.Errorf("Code '%s' not found", code)
	}

	gates := make([]*Gate, 0)

	for _, p := range pointers.([]string) {

		if !strings.HasPrefix(p, "pointer:") {
			return nil, fmt.Errorf("Invalid pointer '%s'", p)
		}

		row, ok := lookup_table.Load(p)

		if !ok {
			return nil, fmt.Errorf("Invalid pointer '%s'", p)
		}

		gates = append(gates, row.(*Gate))
	}

	sort.Slice(gates, func(i, j int) bool {

		inception_i := gates[i].Inception
		cessation_i := gates[i].Cessation

		inception_j := gates[j].Inception
		cessation_j := gates[j].Cessation

		date_i := fmt.Sprintf("%s - %s", inception_i, cessation_i)
		date_j := fmt.Sprintf("%s - %s", inception_j, cessation_j)

		return date_i < date_j
	})

	gates_list := make([]any, len(gates))

	for idx, g := range gates {
		gates_list[idx] = g
	}

	return gates_list, nil
}

// Append indexes data (expected to be *Gate) into the lookup table.
func (l *GatesLookup) Append(ctx context.Context, data any) error {
	return appendData(ctx, lookup_table, data.(*Gate))
}

func appendData(ctx context.Context, table *sync.Map, data *Gate) error {

	idx := atomic.AddInt64(&lookup_idx, 1)

	pointer := fmt.Sprintf("pointer:%d", idx)
	table.Store(pointer, data)

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)

	possible_codes := []string{
		data.Name,
		str_wofid,
	}

	lookup_mu.Lock()
	defer lookup_mu.Unlock()

	for _, code := range possible_codes {

		if code == "" {
			continue
		}

		pointers := make([]string, 0)
		has_pointer := false

		others, ok := table.Load(code)

		if ok {

			pointers = others.([]string)
		}

		if slices.Contains(pointers, pointer) {
			has_pointer = true
		}

		if has_pointer {
			continue
		}

		pointers = append(pointers, pointer)
		table.Store(code, pointers)
	}

	return nil
}
