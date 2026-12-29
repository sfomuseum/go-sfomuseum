package collection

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

// CollectionLookupFunc populates the package lookup table when invoked.
type CollectionLookupFunc func(context.Context)

// CollectionLookup implements curatorial.Lookup backed by SFO Museum collection object data.
type CollectionLookup struct {
	curatorial.Lookup
}

func init() {
	ctx := context.Background()
	curatorial.RegisterLookup(ctx, "collection", NewLookup)
	lookup_idx = int64(0)
}

// NewLookup returns a curatorial.Lookup instance backed by SFO Museum collection object data.
// By default it loads precompiled embedded data from collection.json via "collection://".
// Supported URI host variants also include:
//
//	collection://github
//
// Loads remote data from https://raw.githubusercontent.com/sfomuseum/go-sfomuseum-curatorial/main/data/collection.json.
//
//	collection://iterator?uri={URI}&source={SOURCE}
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

		data_url := "https://raw.githubusercontent.com/sfomuseum/go-sfomuseum-curatorial/main/data/collection.json"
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
		fh, err := fs.Open("collection.json")

		if err != nil {
			return nil, fmt.Errorf("Failed to load local precompiled data, %w", err)
		}

		lookup_func := NewLookupFuncWithReader(ctx, fh)
		return NewLookupWithLookupFunc(ctx, lookup_func)
	}
}

// NewLookupFuncWithReader decodes JSON collection object data from r (closing r immediately)
// and returns a CollectionLookupFunc that populates the lookup table when invoked.
func NewLookupFuncWithReader(ctx context.Context, r io.ReadCloser) CollectionLookupFunc {

	defer r.Close()

	var collection_list []*Object

	err := json.UnmarshalRead(r, &collection_list)

	if err != nil {

		lookup_func := func(ctx context.Context) {
			lookup_init_err = err
		}

		return lookup_func
	}

	return NewLookupFuncWithCollection(ctx, collection_list)
}

// NewLookupFuncWithCollection returns a CollectionLookupFunc that populates the lookup table
// with collection_list when invoked.
func NewLookupFuncWithCollection(ctx context.Context, collection_list []*Object) CollectionLookupFunc {

	lookup_func := func(ctx context.Context) {

		table := new(sync.Map)

		for _, data := range collection_list {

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
func NewLookupWithLookupFunc(ctx context.Context, lookup_func CollectionLookupFunc) (curatorial.Lookup, error) {

	fn := func() {
		lookup_func(ctx)
	}

	lookup_init.Do(fn)

	if lookup_init_err != nil {
		return nil, lookup_init_err
	}

	l := CollectionLookup{}
	return &l, nil
}

// NewLookupFromIterator compiles collection object data from iterator_sources using iterator_uri
// and returns a curatorial.Lookup instance initialized with that data.
func NewLookupFromIterator(ctx context.Context, iterator_uri string, iterator_sources ...string) (curatorial.Lookup, error) {

	collection_list, err := CompileCollectionData(ctx, iterator_uri, iterator_sources...)

	if err != nil {
		return nil, fmt.Errorf("Failed to compile collection data, %w", err)
	}

	lookup_func := NewLookupFuncWithCollection(ctx, collection_list)
	return NewLookupWithLookupFunc(ctx, lookup_func)
}

// Find returns all *Object records matching code, or NotFound if no matching records exist.
func (l *CollectionLookup) Find(ctx context.Context, code string) ([]any, error) {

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

		candidates = append(candidates, row.(*Object))
	}

	return candidates, nil
}

// Append indexes data (expected to be *Object) into the lookup table.
func (l *CollectionLookup) Append(ctx context.Context, data any) error {
	return appendData(ctx, lookup_table, data.(*Object))
}

func appendData(ctx context.Context, table *sync.Map, data *Object) error {

	idx := atomic.AddInt64(&lookup_idx, 1)

	pointer := fmt.Sprintf("pointer:%d", idx)
	table.Store(pointer, data)

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)
	str_sfomid := strconv.FormatInt(data.SFOMuseumId, 10)
	accno := data.AccessionNumber

	possible_codes := []string{
		str_wofid,
		str_sfomid,
		accno,
		fmt.Sprintf("wof:id=%s", str_wofid),
		fmt.Sprintf("sfomuseum:object_id=%s", str_sfomid),
		fmt.Sprintf("sfomuseum:accession_number=%s", accno),
	}

	if data.CallNumber != "" {
		possible_codes = append(possible_codes, data.CallNumber)
		possible_codes = append(possible_codes, fmt.Sprintf("sfomuseum:callnumber=%s", data.CallNumber))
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
