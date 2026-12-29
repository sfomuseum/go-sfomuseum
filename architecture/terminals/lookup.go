package terminals

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	_ "log"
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

// DATA_JSON is the filename of the embedded precompiled terminals JSON data file.
const DATA_JSON string = "terminals.json"

var lookup_table *sync.Map
var lookup_idx int64
var lookup_mu sync.Mutex

var lookup_init sync.Once
var lookup_init_err error

// TerminalsLookupFunc populates the package lookup table when invoked.
type TerminalsLookupFunc func(context.Context)

// TerminalsLookup implements architecture.Lookup backed by SFO Museum terminal data.
type TerminalsLookup struct {
	architecture.Lookup
}

func init() {
	ctx := context.Background()
	architecture.RegisterLookup(ctx, "terminals", NewLookup)

	lookup_idx = int64(0)
}

// NewLookup returns an architecture.Lookup instance backed by SFO Museum terminal data.
// By default it loads precompiled embedded data from DATA_JSON (for example, "terminals://").
// Supported URI host variants also include:
//
//	terminals://github
//
// Loads remote data from https://raw.githubusercontent.com/sfomuseum/go-sfomuseum-architecture/main/data/terminals.json.
//
//	terminals://iterator?uri={URI}&source={SOURCE}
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

// NewLookupFuncWithReader decodes JSON terminal data from r (closing r immediately)
// and returns a TerminalsLookupFunc that populates the lookup table when invoked.
func NewLookupFuncWithReader(ctx context.Context, r io.ReadCloser) TerminalsLookupFunc {

	defer r.Close()

	var terminals_list []*Terminal

	dec := jsontext.NewDecoder(r)
	err := json.UnmarshalDecode(dec, &terminals_list)

	if err != nil {

		lookup_func := func(ctx context.Context) {
			lookup_init_err = err
		}

		return lookup_func
	}

	return NewLookupFuncWithTerminals(ctx, terminals_list)
}

// NewLookupFuncWithTerminals returns a TerminalsLookupFunc that populates the lookup table
// with terminals_list when invoked.
func NewLookupFuncWithTerminals(ctx context.Context, terminals_list []*Terminal) TerminalsLookupFunc {

	lookup_func := func(ctx context.Context) {

		table := new(sync.Map)

		for _, data := range terminals_list {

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
func NewLookupWithLookupFunc(ctx context.Context, lookup_func TerminalsLookupFunc) (architecture.Lookup, error) {

	fn := func() {
		lookup_func(ctx)
	}

	lookup_init.Do(fn)

	if lookup_init_err != nil {
		return nil, lookup_init_err
	}

	l := TerminalsLookup{}
	return &l, nil
}

// NewLookupFromIterator compiles terminal data from iterator_sources using iterator_uri
// and returns an architecture.Lookup instance initialized with that data.
func NewLookupFromIterator(ctx context.Context, iterator_uri string, iterator_sources ...string) (architecture.Lookup, error) {

	terminals_list, err := CompileTerminalsData(ctx, iterator_uri, iterator_sources...)

	if err != nil {
		return nil, fmt.Errorf("Failed to compile terminals data, %w", err)
	}

	lookup_func := NewLookupFuncWithTerminals(ctx, terminals_list)
	return NewLookupWithLookupFunc(ctx, lookup_func)
}

// Find returns all *Terminal records matching code, sorted by inception and cessation dates.
func (l *TerminalsLookup) Find(ctx context.Context, code string) ([]any, error) {

	pointers, ok := lookup_table.Load(code)

	if !ok {
		return nil, fmt.Errorf("Code '%s' not found", code)
	}

	terminals := make([]*Terminal, 0)

	for _, p := range pointers.([]string) {

		if !strings.HasPrefix(p, "pointer:") {
			return nil, fmt.Errorf("Invalid pointer '%s'", p)
		}

		row, ok := lookup_table.Load(p)

		if !ok {
			return nil, fmt.Errorf("Invalid pointer '%s'", p)
		}

		terminals = append(terminals, row.(*Terminal))
	}

	sort.Slice(terminals, func(i, j int) bool {

		inception_i := terminals[i].Inception
		cessation_i := terminals[i].Cessation

		inception_j := terminals[j].Inception
		cessation_j := terminals[j].Cessation

		date_i := fmt.Sprintf("%s - %s", inception_i, cessation_i)
		date_j := fmt.Sprintf("%s - %s", inception_j, cessation_j)

		return date_i < date_j
	})

	terminals_list := make([]any, len(terminals))

	for idx, t := range terminals {
		terminals_list[idx] = t
	}

	return terminals_list, nil
}

// Append indexes data (expected to be *Terminal) into the lookup table.
func (l *TerminalsLookup) Append(ctx context.Context, data any) error {
	return appendData(ctx, lookup_table, data.(*Terminal))
}

func appendData(ctx context.Context, table *sync.Map, data *Terminal) error {

	idx := atomic.AddInt64(&lookup_idx, 1)

	pointer := fmt.Sprintf("pointer:%d", idx)
	table.Store(pointer, data)

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)

	possible_codes := []string{
		data.Name,
		str_wofid,
	}

	for _, n := range data.PreferredNames {
		possible_codes = append(possible_codes, n)
	}

	for _, n := range data.VariantNames {
		possible_codes = append(possible_codes, n)
	}

	if data.SFOMuseumId != "" {
		possible_codes = append(possible_codes, data.SFOMuseumId)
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
