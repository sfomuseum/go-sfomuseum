package sfomuseum

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sfomuseum/go-sfomuseum/v2/airfield/airports"
	"github.com/sfomuseum/go-sfomuseum/v2/airfield/data"
)

var lookup_table *sync.Map
var lookup_idx int64
var lookup_mu sync.Mutex

var lookup_init sync.Once
var lookup_init_err error

// SFOMuseumLookupFunc populates the package lookup table when invoked.
type SFOMuseumLookupFunc func(context.Context)

// SFOMuseumLookup implements airports.AirportsLookup backed by SFO Museum airport data.
type SFOMuseumLookup struct {
	airports.AirportsLookup
}

func init() {
	ctx := context.Background()
	airports.RegisterAirportsLookup(ctx, "sfomuseum", NewSFOMuseumLookup)

	lookup_idx = int64(0)
}

// NewSFOMuseumLookup returns an airports.AirportsLookup instance. By default it loads precompiled embedded data
// from DATA_JSON via "sfomuseum://". Supported URI variants also include:
//
//	sfomuseum://github
//
// Loads remote data from DATA_GITHUB.
//
//	sfomuseum://iterator?uri={URI}&source={SOURCE}
//
// Compiles data at runtime using a github.com/whosonfirst/go-whosonfirst/v5/iterate iterator.
func NewSFOMuseumLookup(ctx context.Context, uri string) (airports.AirportsLookup, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	// Account for both:
	// airfield.NewLookup(ctx, "airports://sfomuseum/github")
	// airports.NewAirportsLookup(ctx, "sfomuseum://github")

	var source string

	switch u.Host {
	case "sfomuseum":
		source = u.Path
	default:
		source = u.Host
	}

	switch source {
	case "iterator":

		q := u.Query()

		iterator_uri := q.Get("uri")
		iterator_sources := q["source"]

		slog.Debug("Create new airports lookup from iterator", "uri", iterator_uri, "sources", iterator_sources)

		return NewSFOMuseumLookupFromIterator(ctx, iterator_uri, iterator_sources...)

	case "github":

		slog.Debug("Create new airports lookup from github", "uri", DATA_GITHUB)

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, DATA_GITHUB, nil)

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

		lookup_func := NewSFOMuseumLookupFuncWithReader(ctx, rsp.Body)
		return NewSFOMuseumLookupWithLookupFunc(ctx, lookup_func)

	default:

		slog.Debug("Create new airports lookup from embed", "uri", DATA_JSON)

		fs := data.FS
		fh, err := fs.Open(DATA_JSON)

		if err != nil {
			return nil, fmt.Errorf("Failed to load local precompiled data, %w", err)
		}

		lookup_func := NewSFOMuseumLookupFuncWithReader(ctx, fh)
		return NewSFOMuseumLookupWithLookupFunc(ctx, lookup_func)
	}
}

// NewSFOMuseumLookupFuncWithReader decodes JSON airport data from r (closing r immediately)
// and returns an SFOMuseumLookupFunc that populates the lookup table when invoked.
func NewSFOMuseumLookupFuncWithReader(ctx context.Context, r io.ReadCloser) SFOMuseumLookupFunc {

	defer r.Close()

	var airports_list []*Airport

	err := json.UnmarshalRead(r, &airports_list)

	if err != nil {

		lookup_func := func(ctx context.Context) {
			lookup_init_err = err
		}

		return lookup_func
	}

	return NewSFOMuseumLookupFuncWithAirports(ctx, airports_list)
}

// NewSFOMuseumLookupFuncWithAirports returns an SFOMuseumLookupFunc that populates the lookup table
// with airports_list when invoked.
func NewSFOMuseumLookupFuncWithAirports(ctx context.Context, airports_list []*Airport) SFOMuseumLookupFunc {

	lookup_func := func(ctx context.Context) {

		table := new(sync.Map)

		for _, data := range airports_list {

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

// NewSFOMuseumLookupWithLookupFunc returns an airports.AirportsLookup instance initialized once using lookup_func.
func NewSFOMuseumLookupWithLookupFunc(ctx context.Context, lookup_func SFOMuseumLookupFunc) (airports.AirportsLookup, error) {

	fn := func() {
		lookup_func(ctx)
	}

	lookup_init.Do(fn)

	if lookup_init_err != nil {
		return nil, lookup_init_err
	}

	l := SFOMuseumLookup{}
	return &l, nil
}

// NewSFOMuseumLookupFromIterator compiles airport data from iterator_sources using iterator_uri
// and returns an airports.AirportsLookup instance initialized with that data.
func NewSFOMuseumLookupFromIterator(ctx context.Context, iterator_uri string, iterator_sources ...string) (airports.AirportsLookup, error) {

	airports_list, err := CompileAirportsData(ctx, iterator_uri, iterator_sources...)

	if err != nil {
		return nil, fmt.Errorf("Failed to compile airport data, %w", err)
	}

	lookup_func := NewSFOMuseumLookupFuncWithAirports(ctx, airports_list)
	return NewSFOMuseumLookupWithLookupFunc(ctx, lookup_func)
}

// Find returns all *Airport records matching code, or airports.NotFound if no matching records exist.
func (l *SFOMuseumLookup) Find(ctx context.Context, code string) ([]any, error) {

	pointers, ok := lookup_table.Load(code)

	if !ok {
		return nil, airports.NotFound{code}
	}

	airport := make([]any, 0)

	for _, p := range pointers.([]string) {

		if !strings.HasPrefix(p, "pointer:") {
			return nil, fmt.Errorf("Invalid pointer, '%s'", p)
		}

		row, ok := lookup_table.Load(p)

		if !ok {
			return nil, fmt.Errorf("Invalid pointer, '%s'", p)
		}

		airport = append(airport, row.(*Airport))
	}

	return airport, nil
}

// Append indexes data (expected to be *Airport) into the lookup table.
func (l *SFOMuseumLookup) Append(ctx context.Context, data any) error {
	return appendData(ctx, lookup_table, data.(*Airport))
}

func appendData(ctx context.Context, table *sync.Map, data *Airport) error {

	idx := atomic.AddInt64(&lookup_idx, 1)

	pointer := fmt.Sprintf("pointer:%d", idx)
	table.Store(pointer, data)

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)
	str_sfomid := strconv.FormatInt(data.SFOMuseumId, 10)

	possible_codes := []string{
		str_wofid,
		str_sfomid,
		fmt.Sprintf("wof:id=%s", str_wofid),
		fmt.Sprintf("sfomuseum:airport_id=%s", str_sfomid),
	}

	if data.IATACode != "" {
		possible_codes = append(possible_codes, data.IATACode)
		possible_codes = append(possible_codes, fmt.Sprintf("iata:code=%s", data.IATACode))
	}

	if data.ICAOCode != "" {
		possible_codes = append(possible_codes, data.ICAOCode)
		possible_codes = append(possible_codes, fmt.Sprintf("icao:code=%s", data.ICAOCode))
	}

	if data.WikidataId != "" {
		possible_codes = append(possible_codes, data.WikidataId)
		possible_codes = append(possible_codes, fmt.Sprintf("wikidata:id=%s", data.WikidataId))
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
