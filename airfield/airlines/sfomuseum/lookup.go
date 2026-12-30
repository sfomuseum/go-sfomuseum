package sfomuseum

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/sfomuseum/go-sfomuseum/v2/airfield/airlines"
	"github.com/sfomuseum/go-sfomuseum/v2/airfield/data"
	"github.com/sfomuseum/go-sfomuseum/v2/internal/lookup"
)

var embedded lookup.Cache[Airline]

// SFOMuseumLookupFunc populates the lookup table when invoked.
type SFOMuseumLookupFunc func(context.Context)

// SFOMuseumLookup implements airlines.AirlinesLookup backed by SFO Museum airline data.
type SFOMuseumLookup struct {
	index lookup.Index[Airline]
	airlines.AirlinesLookup
}

func init() {
	ctx := context.Background()
	airlines.RegisterAirlinesLookup(ctx, "sfomuseum", NewSFOMuseumLookup)
}

// NewSFOMuseumLookup returns an airlines.AirlinesLookup instance. By default it loads precompiled embedded data
// from DATA_JSON via "sfomuseum://". Supported URI variants also include:
//
//	sfomuseum://github
//
// Loads remote data from DATA_GITHUB.
//
//	sfomuseum://iterator?uri={URI}&source={SOURCE}
//
// Compiles data at runtime using a github.com/whosonfirst/go-whosonfirst/v5/iterate iterator.
func NewSFOMuseumLookup(ctx context.Context, uri string) (airlines.AirlinesLookup, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	// Account for both:
	// airfield.NewLookup(ctx, "airlines://sfomuseum/github")
	// airlines.NewAirLinesLookup(ctx, "sfomuseum://github")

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

// NewSFOMuseumLookupFuncWithReader decodes JSON airline data from r (closing r immediately)
// and returns an SFOMuseumLookupFunc that populates the lookup table when invoked.
func NewSFOMuseumLookupFuncWithReader(ctx context.Context, r io.ReadCloser) SFOMuseumLookupFunc {

	defer r.Close()

	var airlines_list []*Airline

	err := json.UnmarshalRead(r, &airlines_list)

	if err != nil {
		return lookup.Rows[Airline](nil, err)
	}

	return NewSFOMuseumLookupFuncWithAirlines(ctx, airlines_list)
}

// NewSFOMuseumLookupFuncWithAirlines returns an SFOMuseumLookupFunc that populates the lookup table
// with airlines_list when invoked.
func NewSFOMuseumLookupFuncWithAirlines(ctx context.Context, airlines_list []*Airline) SFOMuseumLookupFunc {

	return lookup.Rows(airlines_list, nil)
}

// NewSFOMuseumLookupWithLookupFunc returns an airlines.AirlinesLookup instance initialized using lookup_func.
func NewSFOMuseumLookupWithLookupFunc(ctx context.Context, lookup_func SFOMuseumLookupFunc) (airlines.AirlinesLookup, error) {

	l := &SFOMuseumLookup{}
	err := l.index.Build(ctx, lookup_func, lookupCodes)

	if err != nil {
		return nil, err
	}

	return l, nil
}

// NewSFOMuseumLookupFromIterator compiles airline data from iterator_sources using iterator_uri
// and returns an airlines.AirlinesLookup instance initialized with that data.
func NewSFOMuseumLookupFromIterator(ctx context.Context, iterator_uri string, iterator_sources ...string) (airlines.AirlinesLookup, error) {

	airline_data, err := CompileAirlinesData(ctx, iterator_uri, iterator_sources...)

	if err != nil {
		return nil, fmt.Errorf("Failed to compile airline data, %w", err)
	}

	lookup_func := NewSFOMuseumLookupFuncWithAirlines(ctx, airline_data)
	return NewSFOMuseumLookupWithLookupFunc(ctx, lookup_func)
}

// Find returns all *Airline records matching code, or airlines.NotFound if no matching records exist.
func (l *SFOMuseumLookup) Find(ctx context.Context, code string) ([]any, error) {

	matches := l.index.Find(code)

	if len(matches) == 0 {
		return nil, airlines.NotFound{code}
	}

	airline := make([]any, len(matches))

	for i, record := range matches {
		airline[i] = record
	}

	return airline, nil
}

// Append indexes data (expected to be *Airline) into the lookup table.
func (l *SFOMuseumLookup) Append(ctx context.Context, data any) error {

	if ctx.Err() != nil {
		return ctx.Err()
	}

	record, ok := data.(*Airline)

	if !ok || record == nil {
		return fmt.Errorf("Expected *Airline, got %T", data)
	}

	l.index.Append(record, lookupCodes(record))
	return nil
}

func lookupCodes(data *Airline) []string {

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)
	str_sfomid := strconv.FormatInt(data.SFOMuseumId, 10)

	possible_codes := []string{
		str_wofid,
		str_sfomid,
		fmt.Sprintf("wof:id=%s", str_wofid),
		fmt.Sprintf("sfomuseum:airline_id=%s", str_sfomid),
	}

	if data.IATACode != "" {
		possible_codes = append(possible_codes, data.IATACode)
		possible_codes = append(possible_codes, fmt.Sprintf("iata:code=%s", data.IATACode))
	}

	if data.ICAOCode != "" {
		possible_codes = append(possible_codes, data.ICAOCode)
		possible_codes = append(possible_codes, fmt.Sprintf("icao:code=%s", data.ICAOCode))
	}

	if data.ICAOCallsign != "" {
		possible_codes = append(possible_codes, data.ICAOCallsign)
		possible_codes = append(possible_codes, fmt.Sprintf("icao:callsign=%s", data.ICAOCallsign))
	}

	if data.WikidataId != "" {
		possible_codes = append(possible_codes, data.WikidataId)
		possible_codes = append(possible_codes, fmt.Sprintf("wikidata:id=%s", data.WikidataId))
	}

	return possible_codes
}
