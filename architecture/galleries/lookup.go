package galleries

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"

	"github.com/sfomuseum/go-sfomuseum/v2/architecture"
	"github.com/sfomuseum/go-sfomuseum/v2/architecture/data"
	"github.com/sfomuseum/go-sfomuseum/v2/internal/lookup"
)

// DATA_JSON is the filename of the embedded precompiled galleries JSON data file.
const DATA_JSON string = "galleries.json"

var embedded lookup.Cache[Gallery]

// GalleriesLookupFunc populates the lookup table when invoked.
type GalleriesLookupFunc func(context.Context)

// GalleriesLookup implements architecture.Lookup backed by SFO Museum gallery data.
type GalleriesLookup struct {
	index lookup.Index[Gallery]
	architecture.Lookup
}

func init() {
	ctx := context.Background()
	architecture.RegisterLookup(ctx, "galleries", NewLookup)
}

// NewLookup returns an architecture.Lookup instance backed by SFO Museum gallery data.
// By default it loads precompiled embedded data from DATA_JSON (for example, "galleries://").
// Supported URI host variants also include:
//
//	galleries://github
//
// Loads remote data from https://raw.githubusercontent.com/sfomuseum/go-sfomuseum-architecture/main/data/galleries.json.
//
//	galleries://iterator?uri={URI}&source={SOURCE}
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

		l := &GalleriesLookup{}
		err = embedded.Load(ctx, &l.index, func() error {
			fs := data.FS
			fh, err := fs.Open(DATA_JSON)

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

// NewLookupFuncWithReader decodes JSON gallery data from r (closing r immediately)
// and returns a GalleriesLookupFunc that populates the lookup table when invoked.
func NewLookupFuncWithReader(ctx context.Context, r io.ReadCloser) GalleriesLookupFunc {

	defer r.Close()

	var galleries_list []*Gallery

	dec := jsontext.NewDecoder(r)
	err := json.UnmarshalDecode(dec, &galleries_list)

	if err != nil {
		return lookup.Rows[Gallery](nil, err)
	}

	return NewLookupFuncWithGalleries(ctx, galleries_list)
}

// NewLookupFuncWithGalleries returns a GalleriesLookupFunc that populates the lookup table
// with galleries_list when invoked.
func NewLookupFuncWithGalleries(ctx context.Context, galleries_list []*Gallery) GalleriesLookupFunc {

	return lookup.Rows(galleries_list, nil)
}

// NewLookupWithLookupFunc returns an architecture.Lookup instance initialized using lookup_func.
func NewLookupWithLookupFunc(ctx context.Context, lookup_func GalleriesLookupFunc) (architecture.Lookup, error) {

	l := &GalleriesLookup{}
	err := l.index.Build(ctx, lookup_func, lookupCodes)

	if err != nil {
		return nil, err
	}

	return l, nil
}

// NewLookupFromIterator compiles gallery data from iterator_sources using iterator_uri
// and returns an architecture.Lookup instance initialized with that data.
func NewLookupFromIterator(ctx context.Context, iterator_uri string, iterator_sources ...string) (architecture.Lookup, error) {

	galleries_list, err := CompileGalleriesData(ctx, iterator_uri, iterator_sources...)

	if err != nil {
		return nil, fmt.Errorf("Failed to compile galleries data, %w", err)
	}

	lookup_func := NewLookupFuncWithGalleries(ctx, galleries_list)
	return NewLookupWithLookupFunc(ctx, lookup_func)
}

// Find returns all *Gallery records matching code, sorted by inception and cessation dates.
func (l *GalleriesLookup) Find(ctx context.Context, code string) ([]any, error) {

	galleries := l.index.Find(code)

	if len(galleries) == 0 {
		return nil, fmt.Errorf("Code '%s' not found", code)
	}

	sort.Slice(galleries, func(i, j int) bool {

		inception_i := galleries[i].Inception
		cessation_i := galleries[i].Cessation

		inception_j := galleries[j].Inception
		cessation_j := galleries[j].Cessation

		date_i := fmt.Sprintf("%s - %s", inception_i, cessation_i)
		date_j := fmt.Sprintf("%s - %s", inception_j, cessation_j)

		return date_i < date_j
	})

	galleries_list := make([]any, len(galleries))

	for idx, g := range galleries {
		galleries_list[idx] = g
	}

	return galleries_list, nil
}

// Append indexes data (expected to be *Gallery) into the lookup table.
func (l *GalleriesLookup) Append(ctx context.Context, data any) error {

	if ctx.Err() != nil {
		return ctx.Err()
	}

	record, ok := data.(*Gallery)

	if !ok || record == nil {
		return fmt.Errorf("Expected *Gallery, got %T", data)
	}

	l.index.Append(record, lookupCodes(record))
	return nil
}

func lookupCodes(data *Gallery) []string {

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)
	str_sfomid := strconv.FormatInt(data.SFOMuseumId, 10)

	possible_codes := []string{
		str_wofid,
		str_sfomid,
	}

	if data.MapId != "" {
		possible_codes = append(possible_codes, data.MapId)
	}

	return possible_codes
}
