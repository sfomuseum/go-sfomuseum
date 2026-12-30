package exhibitions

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

var embedded lookup.Cache[Exhibition]

// ExhibitionsLookupFunc populates the lookup table when invoked.
type ExhibitionsLookupFunc func(context.Context)

// ExhibitionsLookup implements curatorial.Lookup backed by SFO Museum exhibition data.
type ExhibitionsLookup struct {
	index lookup.Index[Exhibition]
	curatorial.Lookup
}

func init() {
	ctx := context.Background()
	curatorial.RegisterLookup(ctx, "exhibitions", NewLookup)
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

		l := &ExhibitionsLookup{}
		err = embedded.Load(ctx, &l.index, func() error {
			fs := data.FS
			fh, err := fs.Open("exhibitions.json")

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

// NewLookupFuncWithReader decodes JSON exhibition data from r (closing r immediately)
// and returns an ExhibitionsLookupFunc that populates the lookup table when invoked.
func NewLookupFuncWithReader(ctx context.Context, r io.ReadCloser) ExhibitionsLookupFunc {

	defer r.Close()

	var exhibitions_list []*Exhibition

	err := json.UnmarshalRead(r, &exhibitions_list)

	if err != nil {
		return lookup.Rows[Exhibition](nil, err)
	}

	return NewLookupFuncWithExhibitions(ctx, exhibitions_list)
}

// NewLookupFuncWithExhibitions returns an ExhibitionsLookupFunc that populates the lookup table
// with exhibitions_list when invoked.
func NewLookupFuncWithExhibitions(ctx context.Context, exhibitions_list []*Exhibition) ExhibitionsLookupFunc {

	return lookup.Rows(exhibitions_list, nil)
}

// NewLookupWithLookupFunc returns a curatorial.Lookup instance initialized using lookup_func.
func NewLookupWithLookupFunc(ctx context.Context, lookup_func ExhibitionsLookupFunc) (curatorial.Lookup, error) {

	l := &ExhibitionsLookup{}
	err := l.index.Build(ctx, lookup_func, lookupCodes)

	if err != nil {
		return nil, err
	}

	return l, nil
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

// Append indexes data (expected to be *Exhibition) into the lookup table.
func (l *ExhibitionsLookup) Append(ctx context.Context, data any) error {

	if ctx.Err() != nil {
		return ctx.Err()
	}

	record, ok := data.(*Exhibition)

	if !ok || record == nil {
		return fmt.Errorf("Expected *Exhibition, got %T", data)
	}

	l.index.Append(record, lookupCodes(record))
	return nil
}

func lookupCodes(data *Exhibition) []string {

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

	return possible_codes
}
