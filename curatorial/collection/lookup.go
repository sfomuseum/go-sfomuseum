package collection

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/sfomuseum/go-sfomuseum/v2/curatorial"
	"github.com/sfomuseum/go-sfomuseum/v2/curatorial/data"
	"github.com/sfomuseum/go-sfomuseum/v2/internal/lookup"
)

var embedded lookup.Cache[Object]

// CollectionLookupFunc populates the lookup table when invoked.
type CollectionLookupFunc func(context.Context)

// CollectionLookup implements curatorial.Lookup backed by SFO Museum collection object data.
type CollectionLookup struct {
	index lookup.Index[Object]
	curatorial.Lookup
}

func init() {
	ctx := context.Background()
	curatorial.RegisterLookup(ctx, "collection", NewLookup)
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

		l := &CollectionLookup{}
		err = embedded.Load(ctx, &l.index, func() error {
			fs := data.FS
			fh, err := fs.Open("collection.json")

			if err != nil {
				return fmt.Errorf("Failed to load local precompiled data, %w", err)
			}

			return l.index.Build(ctx, NewLookupFuncWithReader(ctx, fh), lookupCodes)
		})

		if err != nil {
			return nil, err
		}

		return l, nil
	}
}

// NewLookupFuncWithReader decodes JSON collection object data from r (closing r immediately)
// and returns a CollectionLookupFunc that populates the lookup table when invoked.
func NewLookupFuncWithReader(ctx context.Context, r io.ReadCloser) CollectionLookupFunc {

	defer r.Close()

	var collection_list []*Object

	err := json.UnmarshalRead(r, &collection_list)

	if err != nil {
		return lookup.Rows[Object](nil, err)
	}

	return NewLookupFuncWithCollection(ctx, collection_list)
}

// NewLookupFuncWithCollection returns a CollectionLookupFunc that populates the lookup table
// with collection_list when invoked.
func NewLookupFuncWithCollection(ctx context.Context, collection_list []*Object) CollectionLookupFunc {

	return lookup.Rows(collection_list, nil)
}

// NewLookupWithLookupFunc returns a curatorial.Lookup instance initialized using lookup_func.
func NewLookupWithLookupFunc(ctx context.Context, lookup_func CollectionLookupFunc) (curatorial.Lookup, error) {

	l := &CollectionLookup{}
	err := l.index.Build(ctx, lookup_func, lookupCodes)

	if err != nil {
		return nil, err
	}

	return l, nil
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

	matches := l.index.Find(code)

	if len(matches) == 0 {
		return nil, NotFound{code}
	}

	candidates := make([]any, len(matches))

	for i, record := range matches {
		candidates[i] = record
	}

	return candidates, nil
}

// Append indexes data (expected to be *Object) into the lookup table.
func (l *CollectionLookup) Append(ctx context.Context, data any) error {

	if ctx.Err() != nil {
		return ctx.Err()
	}

	record, ok := data.(*Object)

	if !ok || record == nil {
		return fmt.Errorf("Expected *Object, got %T", data)
	}

	l.index.Append(record, lookupCodes(record))
	return nil
}

func lookupCodes(data *Object) []string {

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

	return possible_codes
}
