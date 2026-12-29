package galleries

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

// DATA_JSON is the filename of the embedded precompiled galleries JSON data file.
const DATA_JSON string = "galleries.json"

var lookup_table *sync.Map
var lookup_idx int64
var lookup_mu sync.Mutex

var lookup_init sync.Once
var lookup_init_err error

// GalleriesLookupFunc populates the package lookup table when invoked.
type GalleriesLookupFunc func(context.Context)

// GalleriesLookup implements architecture.Lookup backed by SFO Museum gallery data.
type GalleriesLookup struct {
	architecture.Lookup
}

func init() {
	ctx := context.Background()
	architecture.RegisterLookup(ctx, "galleries", NewLookup)

	lookup_idx = int64(0)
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

		fs := data.FS
		fh, err := fs.Open(DATA_JSON)

		if err != nil {
			return nil, fmt.Errorf("Failed to load local precompiled data, %w", err)
		}

		lookup_func := NewLookupFuncWithReader(ctx, fh)
		return NewLookupWithLookupFunc(ctx, lookup_func)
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

		lookup_func := func(ctx context.Context) {
			lookup_init_err = err
		}

		return lookup_func
	}

	return NewLookupFuncWithGalleries(ctx, galleries_list)
}

// NewLookupFuncWithGalleries returns a GalleriesLookupFunc that populates the lookup table
// with galleries_list when invoked.
func NewLookupFuncWithGalleries(ctx context.Context, galleries_list []*Gallery) GalleriesLookupFunc {

	lookup_func := func(ctx context.Context) {

		table := new(sync.Map)

		for _, data := range galleries_list {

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
func NewLookupWithLookupFunc(ctx context.Context, lookup_func GalleriesLookupFunc) (architecture.Lookup, error) {

	fn := func() {
		lookup_func(ctx)
	}

	lookup_init.Do(fn)

	if lookup_init_err != nil {
		return nil, lookup_init_err
	}

	l := GalleriesLookup{}
	return &l, nil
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

	pointers, ok := lookup_table.Load(code)

	if !ok {
		return nil, fmt.Errorf("Code '%s' not found", code)
	}

	galleries := make([]*Gallery, 0)

	for _, p := range pointers.([]string) {

		if !strings.HasPrefix(p, "pointer:") {
			return nil, fmt.Errorf("Invalid pointer '%s'", p)
		}

		row, ok := lookup_table.Load(p)

		if !ok {
			return nil, fmt.Errorf("Invalid pointer '%s'", p)
		}

		galleries = append(galleries, row.(*Gallery))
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
	return appendData(ctx, lookup_table, data.(*Gallery))
}

func appendData(ctx context.Context, table *sync.Map, data *Gallery) error {

	idx := atomic.AddInt64(&lookup_idx, 1)

	pointer := fmt.Sprintf("pointer:%d", idx)
	table.Store(pointer, data)

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)
	str_sfomid := strconv.FormatInt(data.SFOMuseumId, 10)

	possible_codes := []string{
		str_wofid,
		str_sfomid,
	}

	if data.MapId != "" {
		possible_codes = append(possible_codes, data.MapId)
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
