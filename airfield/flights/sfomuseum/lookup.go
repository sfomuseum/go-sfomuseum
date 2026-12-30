package sfomuseum

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/sfomuseum/go-sfomuseum/v2/airfield/flights"
	"github.com/sfomuseum/go-sfomuseum/v2/internal/lookup"
	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-whosonfirst/v5/iterate"
	"github.com/whosonfirst/go-whosonfirst/v5/uri"
)

// FlightsLookupFunc populates the lookup table when invoked.
type FlightsLookupFunc func(context.Context)

// FlightsLookup implements flights.FlightsLookup for locating existing (WOF) flight records.
type FlightsLookup struct {
	index lookup.Index[Flight]
	flights.FlightsLookup
}

func init() {
	ctx := context.Background()
	flights.RegisterFlightsLookup(ctx, "sfomuseum", NewSFOMuseumLookup)
}

// NewSFOMuseumLookup returns a flights.FlightsLookup instance backed by SFO Museum flight data.
// Only the "iterator" source is supported (for example, "sfomuseum://iterator?uri={URI}&source={SOURCE}").
func NewSFOMuseumLookup(ctx context.Context, uri string) (flights.FlightsLookup, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	// Account for both:
	// airfield.NewLookup(ctx, "flights://sfomuseum/iterator")
	// airlines.NewAirLinesLookup(ctx, "sfomuseum://iterator")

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

	default:

		return nil, fmt.Errorf("Invalid or unsupported constructor (URI)")
	}
}

// NewSFOMuseumLookupFuncWithReader decodes JSON flight data from r (closing r immediately)
// and returns a FlightsLookupFunc that populates the lookup table when invoked.
func NewSFOMuseumLookupFuncWithReader(ctx context.Context, r io.ReadCloser) FlightsLookupFunc {

	defer r.Close()

	var flights_list []*Flight

	err := json.UnmarshalRead(r, &flights_list)

	if err != nil {
		return lookup.Rows[Flight](nil, err)
	}

	return NewSFOMuseumLookupFuncWithFlights(ctx, flights_list)
}

// NewSFOMuseumLookupFuncWithFlights returns a FlightsLookupFunc that populates the lookup table
// with flights_list when invoked.
func NewSFOMuseumLookupFuncWithFlights(ctx context.Context, flights_list []*Flight) FlightsLookupFunc {

	return lookup.Rows(flights_list, nil)
}

// NewSFOMuseumLookupWithLookupFunc returns a flights.FlightsLookup instance initialized using lookup_func.
func NewSFOMuseumLookupWithLookupFunc(ctx context.Context, lookup_func FlightsLookupFunc) (flights.FlightsLookup, error) {

	l := &FlightsLookup{}
	err := l.index.Build(ctx, lookup_func, lookupCodes)

	if err != nil {
		return nil, err
	}

	return l, nil
}

// NewSFOMuseumLookupFromIterator compiles flight data from iterator_sources using iterator_uri
// and returns a flights.FlightsLookup instance initialized with that data.
func NewSFOMuseumLookupFromIterator(ctx context.Context, iterator_uri string, iterator_sources ...string) (flights.FlightsLookup, error) {

	flights_list, err := CompileFlightsData(ctx, iterator_uri, iterator_sources...)

	if err != nil {
		return nil, fmt.Errorf("Failed to compile flight data, %w", err)
	}

	lookup_func := NewSFOMuseumLookupFuncWithFlights(ctx, flights_list)
	return NewSFOMuseumLookupWithLookupFunc(ctx, lookup_func)
}

// Find returns all *Flight records matching code, or flights.NotFound if no matching records exist.
func (l *FlightsLookup) Find(ctx context.Context, code string) ([]any, error) {

	matches := l.index.Find(code)

	if len(matches) == 0 {
		return nil, flights.NotFound{code}
	}

	flights_list := make([]any, len(matches))

	for i, record := range matches {
		flights_list[i] = record
	}

	return flights_list, nil
}

// Append indexes data (expected to be *Flight) into the lookup table.
func (l *FlightsLookup) Append(ctx context.Context, data any) error {

	if ctx.Err() != nil {
		return ctx.Err()
	}

	record, ok := data.(*Flight)

	if !ok || record == nil {
		return fmt.Errorf("Expected *Flight, got %T", data)
	}

	l.index.Append(record, lookupCodes(record))
	return nil
}

func lookupCodes(data *Flight) []string {

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)
	str_sfomid := data.SFOMuseumFlightId

	possible_codes := []string{
		str_wofid,
		str_sfomid,
	}

	return possible_codes
}

// CompileFlightsData generates a list of Flight records to be used as source data for a FlightsLookup instance.
// The records are compiled by iterating over one or more sources: iterator_uri is a valid
// github.com/whosonfirst/go-whosonfirst/v5/iterate URI and iterator_sources are one or more source URIs to process.
func CompileFlightsData(ctx context.Context, iterator_uri string, iterator_sources ...string) ([]*Flight, error) {

	lookup := make([]*Flight, 0)
	mu := new(sync.RWMutex)

	iter, err := iterate.NewIterator(ctx, iterator_uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to create iterator, %w", err)
	}

	for rec, err := range iter.Iterate(ctx, iterator_sources...) {

		if err != nil {
			return nil, err
		}

		select {
		case <-ctx.Done():
			rec.Body.Close()
			continue
		default:
			// pass
		}

		_, uri_args, err := uri.ParseURI(rec.Path)

		if err != nil {
			rec.Body.Close()
			return nil, fmt.Errorf("Failed to parse %s, %w", rec.Path, err)
		}

		if uri_args.IsAlternate {
			rec.Body.Close()
			continue
		}

		body, err := rec.ReadAllAndClose()

		if err != nil {
			return nil, fmt.Errorf("Failed load feature from %s, %w", rec.Path, err)
		}

		wofid_rsp := gjson.GetBytes(body, "properties.wof:id")
		sfomid_rsp := gjson.GetBytes(body, "properties.sfomuseum:flight_id")

		if !wofid_rsp.Exists() {
			return nil, fmt.Errorf("Missing wof:id property (%s)", rec.Path)
		}

		if !sfomid_rsp.Exists() {
			return nil, fmt.Errorf("Missing sfomuseum:flight_id property (%s)", rec.Path)
		}

		fl := &Flight{
			WhosOnFirstId:     wofid_rsp.Int(),
			SFOMuseumFlightId: sfomid_rsp.String(),
		}

		mu.Lock()
		lookup = append(lookup, fl)
		mu.Unlock()
	}

	return lookup, nil
}
