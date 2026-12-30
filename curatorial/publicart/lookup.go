package publicart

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

var embedded lookup.Cache[PublicArtWork]

// PublicArtLookupFunc populates the lookup table when invoked.
type PublicArtLookupFunc func(context.Context)

// PublicArtLookup implements curatorial.Lookup backed by SFO Museum public artwork data.
type PublicArtLookup struct {
	index lookup.Index[PublicArtWork]
	curatorial.Lookup
}

func init() {
	ctx := context.Background()
	curatorial.RegisterLookup(ctx, "publicart", NewLookup)
}

// NewLookup returns a curatorial.Lookup instance backed by SFO Museum public artwork data.
// By default it loads precompiled embedded data from publicart.json via "publicart://".
// Supported URI host variants also include:
//
//	publicart://github
//
// Loads remote data from https://raw.githubusercontent.com/sfomuseum/go-sfomuseum-curatorial/main/data/publicart.json.
//
//	publicart://iterator?uri={URI}&source={SOURCE}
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

		data_url := "https://raw.githubusercontent.com/sfomuseum/go-sfomuseum-curatorial/main/data/publicart.json"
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

		l := &PublicArtLookup{}
		err = embedded.Load(ctx, &l.index, func() error {
			fs := data.FS
			fh, err := fs.Open("publicart.json")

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

// NewLookupFuncWithReader decodes JSON public artwork data from r (closing r immediately)
// and returns a PublicArtLookupFunc that populates the lookup table when invoked.
func NewLookupFuncWithReader(ctx context.Context, r io.ReadCloser) PublicArtLookupFunc {

	defer r.Close()

	var publicart_list []*PublicArtWork

	err := json.UnmarshalRead(r, &publicart_list)

	if err != nil {
		return lookup.Rows[PublicArtWork](nil, err)
	}

	return NewLookupFuncWithPublicArtWorks(ctx, publicart_list)
}

// NewLookupFuncWithPublicArtWorks returns a PublicArtLookupFunc that populates the lookup table
// with publicart_list when invoked.
func NewLookupFuncWithPublicArtWorks(ctx context.Context, publicart_list []*PublicArtWork) PublicArtLookupFunc {

	return lookup.Rows(publicart_list, nil)
}

// NewLookupWithLookupFunc returns a curatorial.Lookup instance initialized using lookup_func.
func NewLookupWithLookupFunc(ctx context.Context, lookup_func PublicArtLookupFunc) (curatorial.Lookup, error) {

	l := &PublicArtLookup{}
	err := l.index.Build(ctx, lookup_func, lookupCodes)

	if err != nil {
		return nil, err
	}

	return l, nil
}

// NewLookupFromIterator compiles public artwork data from iterator_sources using iterator_uri
// and returns a curatorial.Lookup instance initialized with that data.
func NewLookupFromIterator(ctx context.Context, iterator_uri string, iterator_sources ...string) (curatorial.Lookup, error) {

	publicart_list, err := CompilePublicArtWorksData(ctx, iterator_uri, iterator_sources...)

	if err != nil {
		return nil, fmt.Errorf("Failed to compile public art work data, %w", err)
	}

	lookup_func := NewLookupFuncWithPublicArtWorks(ctx, publicart_list)
	return NewLookupWithLookupFunc(ctx, lookup_func)
}

// Find returns all *PublicArtWork records matching code, or NotFound if no matching records exist.
func (l *PublicArtLookup) Find(ctx context.Context, code string) ([]any, error) {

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

// Append indexes data (expected to be *PublicArtWork) into the lookup table.
func (l *PublicArtLookup) Append(ctx context.Context, data any) error {

	if ctx.Err() != nil {
		return ctx.Err()
	}

	record, ok := data.(*PublicArtWork)

	if !ok || record == nil {
		return fmt.Errorf("Expected *PublicArtWork, got %T", data)
	}

	l.index.Append(record, lookupCodes(record))
	return nil
}

func lookupCodes(data *PublicArtWork) []string {

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)
	str_sfomid := strconv.FormatInt(data.SFOMuseumId, 10)

	possible_codes := []string{
		str_wofid,
		str_sfomid,
		fmt.Sprintf("wof:id=%s", str_wofid),
		fmt.Sprintf("sfomuseum:object_id=%s", str_sfomid),
	}

	if data.MapId != "" {
		possible_codes = append(possible_codes, data.MapId)
		possible_codes = append(possible_codes, fmt.Sprintf("sfomuseum:map_id=%s", data.MapId))
	}

	return possible_codes
}
