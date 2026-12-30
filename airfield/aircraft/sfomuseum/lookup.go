package sfomuseum

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	_ "log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/sfomuseum/go-sfomuseum/v2/airfield/aircraft"
	"github.com/sfomuseum/go-sfomuseum/v2/airfield/data"
	"github.com/sfomuseum/go-sfomuseum/v2/internal/lookup"
)

var embedded lookup.Cache[Aircraft]

// SFOMuseumLookupFunc populates the lookup table when invoked.
type SFOMuseumLookupFunc func(context.Context)

// SFOMuseumLookup implements aircraft.AircraftLookup backed by SFO Museum aircraft data.
type SFOMuseumLookup struct {
	index lookup.Index[Aircraft]
	aircraft.AircraftLookup
}

func init() {
	ctx := context.Background()
	aircraft.RegisterAircraftLookup(ctx, "sfomuseum", NewSFOMuseumLookup)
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
		source = strings.TrimPrefix(u.Path, "/")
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

		l := &SFOMuseumLookup{}
		err = embedded.Load(ctx, &l.index, func() error {
			fs := data.FS
			fh, err := fs.Open(DATA_JSON)

			if err != nil {
				return fmt.Errorf("Failed to load local precompiled data, %w", err)
			}

			return l.index.Build(ctx, NewSFOMuseumLookupFuncWithReader(ctx, fh), lookupCodes)
		})

		if err != nil {
			return nil, err
		}

		return l, nil
	}

}

// NewSFOMuseumLookupFuncWithReader decodes JSON aircraft data from r (closing r immediately)
// and returns an SFOMuseumLookupFunc that populates the lookup table when invoked.
func NewSFOMuseumLookupFuncWithReader(ctx context.Context, r io.ReadCloser) SFOMuseumLookupFunc {

	defer r.Close()

	var aircraft_list []*Aircraft

	err := json.UnmarshalRead(r, &aircraft_list)

	if err != nil {
		return lookup.Rows[Aircraft](nil, err)
	}

	return NewSFOMuseumLookupFuncWithAircraft(ctx, aircraft_list)
}

// NewSFOMuseumLookupFuncWithAircraft returns an SFOMuseumLookupFunc that populates the lookup table
// with aircraft_list when invoked.
func NewSFOMuseumLookupFuncWithAircraft(ctx context.Context, aircraft_list []*Aircraft) SFOMuseumLookupFunc {

	return lookup.Rows(aircraft_list, nil)
}

// NewSFOMuseumLookupWithLookupFunc returns an aircraft.AircraftLookup instance initialized using lookup_func.
func NewSFOMuseumLookupWithLookupFunc(ctx context.Context, lookup_func SFOMuseumLookupFunc) (aircraft.AircraftLookup, error) {

	l := &SFOMuseumLookup{}
	err := l.index.Build(ctx, lookup_func, lookupCodes)

	if err != nil {
		return nil, err
	}

	return l, nil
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

	matches := l.index.Find(code)

	if len(matches) == 0 {
		return nil, aircraft.NotFound{code}
	}

	aircraft := make([]any, len(matches))

	for i, record := range matches {
		aircraft[i] = record
	}

	return aircraft, nil
}

// Append indexes data (expected to be *Aircraft) into the lookup table.
func (l *SFOMuseumLookup) Append(ctx context.Context, data any) error {

	if ctx.Err() != nil {
		return ctx.Err()
	}

	record, ok := data.(*Aircraft)

	if !ok || record == nil {
		return fmt.Errorf("Expected *Aircraft, got %T", data)
	}

	l.index.Append(record, lookupCodes(record))
	return nil
}

func lookupCodes(data *Aircraft) []string {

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

	return possible_codes
}
