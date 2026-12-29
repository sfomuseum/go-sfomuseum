package exhibitions

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sfomuseum/go-sfomuseum/v2/curatorial"
	"github.com/sfomuseum/go-sfomuseum/v2/curatorial/data"
)

var lookup_table *sync.Map
var lookup_idx int64
var lookup_mu sync.Mutex

var lookup_init sync.Once
var lookup_init_err error

// ExhibitionsLookupFunc populates the package lookup table when invoked.
type ExhibitionsLookupFunc func(context.Context)

// ExhibitionsLookup implements curatorial.Lookup backed by SFO Museum exhibition data.
type ExhibitionsLookup struct {
	curatorial.Lookup
}

func init() {
	ctx := context.Background()
	curatorial.RegisterLookup(ctx, "exhibitions", NewLookup)
	lookup_idx = int64(0)
}

// NewLookup returns a curatorial.Lookup instance backed by SFO Museum exhibition data.
// By default it loads precompiled embedded data from exhibitions.json via "exhibitions://".
// Supported URI host variants also include:
//
//	exhibitions://github
//
// Loads remote data from https://raw.githubusercontent.com/sfomuseum/go-sfomuseum-curatorial/main/data/exhibitions.json.
//
//	exhibitions://iterator?uri={URI}&source={SOURCE}
//
// Compiles data at runtime using a github.com/whosonfirst/go-whosonfirst/v5/iterate iterator.
func NewLookup(ctx context.Context, uri string) (curatorial.Lookup, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	// Reminder: u.Scheme is used by the curatorial.Lookup constructor

	switch u.Host {
	case "iterator":

		q := u.Query()

		iterator_uri := q.Get("uri")
		iterator_sources := q["source"]

		return NewLookupFromIterator(ctx, iterator_uri, iterator_sources...)

	case "github":

		data_url := "https://raw.githubusercontent.com/sfomuseum/go-sfomuseum-curatorial/main/data/exhibitions.json"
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
		fh, err := fs.Open("exhibitions.json")

		if err != nil {
			return nil, fmt.Errorf("Failed to load local precompiled data, %w", err)
		}

		lookup_func := NewLookupFuncWithReader(ctx, fh)
		return NewLookupWithLookupFunc(ctx, lookup_func)
	}
}

// NewLookupFuncWithReader decodes JSON exhibition data from r (closing r immediately)
// and returns an ExhibitionsLookupFunc that populates the lookup table when invoked.
func NewLookupFuncWithReader(ctx context.Context, r io.ReadCloser) ExhibitionsLookupFunc {

	defer r.Close()

	var exhibitions_list []*Exhibition

	err := json.UnmarshalRead(r, &exhibitions_list)

	if err != nil {

		lookup_func := func(ctx context.Context) {
			lookup_init_err = err
		}

		return lookup_func
	}

	return NewLookupFuncWithExhibitions(ctx, exhibitions_list)
}

// NewLookupFuncWithExhibitions returns an ExhibitionsLookupFunc that populates the lookup table
// with exhibitions_list when invoked.
func NewLookupFuncWithExhibitions(ctx context.Context, exhibitions_list []*Exhibition) ExhibitionsLookupFunc {

	lookup_func := func(ctx context.Context) {

		table := new(sync.Map)

		for _, data := range exhibitions_list {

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

// NewLookupWithLookupFunc returns a curatorial.Lookup instance initialized once using lookup_func.
func NewLookupWithLookupFunc(ctx context.Context, lookup_func ExhibitionsLookupFunc) (curatorial.Lookup, error) {

	fn := func() {
		lookup_func(ctx)
	}

	lookup_init.Do(fn)

	if lookup_init_err != nil {
		return nil, lookup_init_err
	}

	l := ExhibitionsLookup{}
	return &l, nil
}

// NewLookupFromIterator compiles exhibition data from iterator_sources using iterator_uri
// and returns a curatorial.Lookup instance initialized with that data.
func NewLookupFromIterator(ctx context.Context, iterator_uri string, iterator_sources ...string) (curatorial.Lookup, error) {

	exhibitions_list, err := CompileExhibitionsData(ctx, iterator_uri, iterator_sources...)

	if err != nil {
		return nil, fmt.Errorf("Failed to compile exhibitions data, %w", err)
	}

	lookup_func := NewLookupFuncWithExhibitions(ctx, exhibitions_list)
	return NewLookupWithLookupFunc(ctx, lookup_func)
}

// Find returns all *Exhibition records matching code, or NotFound if no matching records exist.
func (l *ExhibitionsLookup) Find(ctx context.Context, code string) ([]any, error) {

	pointers, ok := lookup_table.Load(code)

	if !ok {
		return nil, NotFound{code}
	}

	candidates := make([]any, 0)

	for _, p := range pointers.([]string) {

		if !strings.HasPrefix(p, "pointer:") {
			return nil, fmt.Errorf("Invalid pointer, %s", p)
		}

		row, ok := lookup_table.Load(p)

		if !ok {
			return nil, fmt.Errorf("Invalid pointer, %s", p)
		}

		candidates = append(candidates, row.(*Exhibition))
	}

	return candidates, nil
}

// Append indexes data (expected to be *Exhibition) into the lookup table.
func (l *ExhibitionsLookup) Append(ctx context.Context, data any) error {
	return appendData(ctx, lookup_table, data.(*Exhibition))
}

func appendData(ctx context.Context, table *sync.Map, data *Exhibition) error {

	idx := atomic.AddInt64(&lookup_idx, 1)

	pointer := fmt.Sprintf("pointer:%d", idx)
	table.Store(pointer, data)

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)
	str_sfomid := strconv.FormatInt(data.SFOMuseumId, 10)

	possible_codes := []string{
		str_wofid,
		str_sfomid,
		fmt.Sprintf("wof:id=%s", str_wofid),
		fmt.Sprintf("sfomuseum:exhibition_id=%s", str_sfomid),
	}

	if data.SFOMuseumWWWId != 0 {
		str_wwwid := strconv.FormatInt(data.SFOMuseumWWWId, 10)
		possible_codes = append(possible_codes, fmt.Sprintf("sfomuseum_www:exhibition_id=%s", str_wwwid))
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
