package sfomuseum

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	_ "log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sfomuseum/go-sfomuseum/v2/airfield/aircraft"
	"github.com/sfomuseum/go-sfomuseum/v2/airfield/data"
)

var lookup_table *sync.Map
var lookup_idx int64
var lookup_mu sync.Mutex

var lookup_init sync.Once
var lookup_init_err error

// SFOMuseumLookupFunc populates the package lookup table when invoked.
type SFOMuseumLookupFunc func(context.Context)

// SFOMuseumLookup implements aircraft.AircraftLookup backed by SFO Museum aircraft data.
type SFOMuseumLookup struct {
	aircraft.AircraftLookup
}

func init() {
	ctx := context.Background()
	aircraft.RegisterAircraftLookup(ctx, "sfomuseum", NewSFOMuseumLookup)

	lookup_idx = int64(0)
}

// NewSFOMuseumLookup returns an aircraft.AircraftLookup instance. By default it loads precompiled embedded data
// from DATA_JSON via "sfomuseum://". Supported URI variants also include:
//
//	sfomuseum://github
//
// Loads remote data from DATA_GITHUB.
//
//	sfomuseum://iterator?uri={URI}&source={SOURCE}
//
// Compiles data at runtime using a github.com/whosonfirst/go-whosonfirst/v5/iterate iterator.
func NewSFOMuseumLookup(ctx context.Context, uri string) (aircraft.AircraftLookup, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	// Account for both:
	// airfield.NewLookup(ctx, "aircraft://sfomuseum/github")
	// aircraft.NewAircraftLookup(ctx, "sfomuseum://github")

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

		return NewSFOMuseumLookupFromIterator(ctx, iterator_uri, iterator_sources...)

	case "github":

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

		fs := data.FS
		fh, err := fs.Open(DATA_JSON)

		if err != nil {
			return nil, fmt.Errorf("Failed to load local precompiled data, %w", err)
		}

		lookup_func := NewSFOMuseumLookupFuncWithReader(ctx, fh)
		return NewSFOMuseumLookupWithLookupFunc(ctx, lookup_func)
	}

}

// NewSFOMuseumLookupFuncWithReader decodes JSON aircraft data from r (closing r immediately)
// and returns an SFOMuseumLookupFunc that populates the lookup table when invoked.
func NewSFOMuseumLookupFuncWithReader(ctx context.Context, r io.ReadCloser) SFOMuseumLookupFunc {

	defer r.Close()

	var aircraft_list []*Aircraft

	err := json.UnmarshalRead(r, &aircraft_list)

	if err != nil {

		lookup_func := func(ctx context.Context) {
			lookup_init_err = err
		}

		return lookup_func
	}

	return NewSFOMuseumLookupFuncWithAircraft(ctx, aircraft_list)
}

// NewSFOMuseumLookupFuncWithAircraft returns an SFOMuseumLookupFunc that populates the lookup table
// with aircraft_list when invoked.
func NewSFOMuseumLookupFuncWithAircraft(ctx context.Context, aircraft_list []*Aircraft) SFOMuseumLookupFunc {

	lookup_func := func(ctx context.Context) {

		table := new(sync.Map)

		for _, data := range aircraft_list {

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

// NewSFOMuseumLookupWithLookupFunc returns an aircraft.AircraftLookup instance initialized once using lookup_func.
func NewSFOMuseumLookupWithLookupFunc(ctx context.Context, lookup_func SFOMuseumLookupFunc) (aircraft.AircraftLookup, error) {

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

// NewSFOMuseumLookupFromIterator compiles aircraft data from iterator_sources using iterator_uri
// and returns an aircraft.AircraftLookup instance initialized with that data.
func NewSFOMuseumLookupFromIterator(ctx context.Context, iterator_uri string, iterator_sources ...string) (aircraft.AircraftLookup, error) {

	aircraft_data, err := CompileAircraftData(ctx, iterator_uri, iterator_sources...)

	if err != nil {
		return nil, fmt.Errorf("Failed to compile aircraft data, %w", err)
	}

	lookup_func := NewSFOMuseumLookupFuncWithAircraft(ctx, aircraft_data)
	return NewSFOMuseumLookupWithLookupFunc(ctx, lookup_func)
}

// Find returns all *Aircraft records matching code, or aircraft.NotFound if no matching records exist.
func (l *SFOMuseumLookup) Find(ctx context.Context, code string) ([]any, error) {

	pointers, ok := lookup_table.Load(code)

	if !ok {
		return nil, aircraft.NotFound{code}
	}

	aircraft := make([]any, 0)

	for _, p := range pointers.([]string) {

		if !strings.HasPrefix(p, "pointer:") {
			return nil, fmt.Errorf("Invalid pointer '%s'", p)
		}

		row, ok := lookup_table.Load(p)

		if !ok {
			return nil, fmt.Errorf("Invalid pointer '%s'", p)
		}

		aircraft = append(aircraft, row.(*Aircraft))
	}

	return aircraft, nil
}

// Append indexes data (expected to be *Aircraft) into the lookup table.
func (l *SFOMuseumLookup) Append(ctx context.Context, data any) error {
	return appendData(ctx, lookup_table, data.(*Aircraft))
}

func appendData(ctx context.Context, table *sync.Map, data *Aircraft) error {

	idx := atomic.AddInt64(&lookup_idx, 1)

	pointer := fmt.Sprintf("pointer:%d", idx)
	table.Store(pointer, data)

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)
	str_sfomid := strconv.FormatInt(data.SFOMuseumId, 10)

	possible_codes := []string{
		str_wofid,
		str_sfomid,
		fmt.Sprintf("wof:id=%s", str_wofid),
		fmt.Sprintf("sfomuseum:aircraft_id=%s", str_sfomid),
	}

	if data.ICAODesignator != "" {
		possible_codes = append(possible_codes, data.ICAODesignator)
		possible_codes = append(possible_codes, fmt.Sprintf("icao:designator=%s", data.ICAODesignator))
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
