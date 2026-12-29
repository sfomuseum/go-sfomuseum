package sfomuseum

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sfomuseum/go-sfomuseum/v2/airfield/flights"
	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-whosonfirst/v5/iterate"
	"github.com/whosonfirst/go-whosonfirst/v5/uri"
)

var lookup_table *sync.Map
var lookup_idx int64
var lookup_mu sync.Mutex

var lookup_init sync.Once
var lookup_init_err error

// FlightsLookupFunc populates the package lookup table when invoked.
type FlightsLookupFunc func(context.Context)

// FlightsLookup implements flights.FlightsLookup for locating existing (WOF) flight records.
type FlightsLookup struct {
	flights.FlightsLookup
}

func init() {
	ctx := context.Background()
	flights.RegisterFlightsLookup(ctx, "sfomuseum", NewSFOMuseumLookup)
	lookup_idx = int64(0)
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

		lookup_func := func(ctx context.Context) {
			lookup_init_err = err
		}

		return lookup_func
	}

	return NewSFOMuseumLookupFuncWithFlights(ctx, flights_list)
}

// NewSFOMuseumLookupFuncWithFlights returns a FlightsLookupFunc that populates the lookup table
// with flights_list when invoked.
func NewSFOMuseumLookupFuncWithFlights(ctx context.Context, flights_list []*Flight) FlightsLookupFunc {

	lookup_func := func(ctx context.Context) {

		table := new(sync.Map)

		for _, data := range flights_list {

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

// NewSFOMuseumLookupWithLookupFunc returns a flights.FlightsLookup instance initialized once using lookup_func.
func NewSFOMuseumLookupWithLookupFunc(ctx context.Context, lookup_func FlightsLookupFunc) (flights.FlightsLookup, error) {

	fn := func() {
		lookup_func(ctx)
	}

	lookup_init.Do(fn)

	if lookup_init_err != nil {
		return nil, lookup_init_err
	}

	l := FlightsLookup{}
	return &l, nil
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

	pointers, ok := lookup_table.Load(code)

	if !ok {
		return nil, flights.NotFound{code}
	}

	flights_list := make([]any, 0)

	for _, p := range pointers.([]string) {

		if !strings.HasPrefix(p, "pointer:") {
			return nil, fmt.Errorf("Invalid pointer '%s'", p)
		}

		row, ok := lookup_table.Load(p)

		if !ok {
			return nil, fmt.Errorf("Invalid pointer '%s'", p)
		}

		flights_list = append(flights_list, row.(*Flight))
	}

	return flights_list, nil
}

// Append indexes data (expected to be *Flight) into the lookup table.
func (l *FlightsLookup) Append(ctx context.Context, data any) error {
	return appendData(ctx, lookup_table, data.(*Flight))
}

func appendData(ctx context.Context, table *sync.Map, data *Flight) error {

	idx := atomic.AddInt64(&lookup_idx, 1)

	pointer := fmt.Sprintf("pointer:%d", idx)
	table.Store(pointer, data)

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)
	str_sfomid := data.SFOMuseumFlightId

	possible_codes := []string{
		str_wofid,
		str_sfomid,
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
