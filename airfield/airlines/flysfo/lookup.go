package flysfo

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sfomuseum/go-sfomuseum/v2/airfield/airlines"
	"github.com/sfomuseum/go-sfomuseum/v2/airfield/data"
)

var lookup_table *sync.Map
var lookup_idx int64
var lookup_mu sync.Mutex

var lookup_init sync.Once
var lookup_init_err error

// FlySFOLookupFunc populates the package lookup table when invoked.
type FlySFOLookupFunc func(context.Context)

// FlySFOLookup implements airlines.AirlinesLookup backed by FlySFO airline data.
type FlySFOLookup struct {
	airlines.AirlinesLookup
}

func init() {
	ctx := context.Background()
	airlines.RegisterAirlinesLookup(ctx, "flysfo", NewFlySFOLookup)

	lookup_idx = int64(0)
}

// NewFlySFOLookup returns an airlines.AirlinesLookup instance backed by FlySFO airline data.
// By default it loads precompiled embedded data from DATA_JSON; passing "flysfo://github" (or "airlines://flysfo/github")
// fetches remote data from DATA_GITHUB.
func NewFlySFOLookup(ctx context.Context, uri string) (airlines.AirlinesLookup, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	// account for both
	// airfield.NewLookup(ctx, "airlines://flysfo/github")
	// airlines.NewAirLinesLookup(ctx, "flysfo://github")

	var source string

	switch u.Host {
	case "flysfo":
		source = u.Path
	default:
		source = u.Host
	}

	switch source {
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

		lookup_func := NewFlySFOLookupFuncWithReader(ctx, rsp.Body)
		return NewFlySFOLookupWithLookupFunc(ctx, lookup_func)

	default:

		fs := data.FS
		fh, err := fs.Open(DATA_JSON)

		if err != nil {
			return nil, fmt.Errorf("Failed to load local precompiled data, %w", err)
		}

		lookup_func := NewFlySFOLookupFuncWithReader(ctx, fh)
		return NewFlySFOLookupWithLookupFunc(ctx, lookup_func)
	}
}

// NewFlySFOLookupFuncWithReader decodes JSON airline data from r (closing r immediately)
// and returns a FlySFOLookupFunc that populates the lookup table when invoked.
func NewFlySFOLookupFuncWithReader(ctx context.Context, r io.ReadCloser) FlySFOLookupFunc {

	defer r.Close()

	var airlines_list []*Airline

	dec := jsontext.NewDecoder(r)
	err := json.UnmarshalDecode(dec, &airlines_list)

	if err != nil {

		lookup_func := func(ctx context.Context) {
			lookup_init_err = err
		}

		return lookup_func
	}

	return NewFlySFOLookupFuncWithAirlines(ctx, airlines_list)
}

// NewFlySFOLookupFuncWithAirlines returns a FlySFOLookupFunc that populates the lookup table
// with airlines_list when invoked.
func NewFlySFOLookupFuncWithAirlines(ctx context.Context, airlines_list []*Airline) FlySFOLookupFunc {

	lookup_func := func(ctx context.Context) {

		table := new(sync.Map)

		for _, data := range airlines_list {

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

// NewFlySFOLookupWithLookupFunc returns an airlines.AirlinesLookup instance initialized once using lookup_func.
func NewFlySFOLookupWithLookupFunc(ctx context.Context, lookup_func FlySFOLookupFunc) (airlines.AirlinesLookup, error) {

	fn := func() {
		lookup_func(ctx)
	}

	lookup_init.Do(fn)

	if lookup_init_err != nil {
		return nil, lookup_init_err
	}

	l := FlySFOLookup{}
	return &l, nil
}

// Find returns all *Airline records matching code (IATA, ICAO, or Who's On First ID),
// or airlines.NotFound if no matching records exist.
func (l *FlySFOLookup) Find(ctx context.Context, code string) ([]any, error) {

	pointers, ok := lookup_table.Load(code)

	if !ok {
		return nil, airlines.NotFound{code}
	}

	airline := make([]any, 0)

	for _, p := range pointers.([]string) {

		if !strings.HasPrefix(p, "pointer:") {
			return nil, errors.New("Invalid pointer")
		}

		row, ok := lookup_table.Load(p)

		if !ok {
			return nil, errors.New("Invalid pointer")
		}

		airline = append(airline, row.(*Airline))
	}

	return airline, nil
}

// Append indexes data (expected to be *Airline) into the lookup table.
func (l *FlySFOLookup) Append(ctx context.Context, data any) error {
	return appendData(ctx, lookup_table, data.(*Airline))
}

func appendData(ctx context.Context, table *sync.Map, data *Airline) error {

	idx := atomic.AddInt64(&lookup_idx, 1)

	pointer := fmt.Sprintf("pointer:%d", idx)
	table.Store(pointer, data)

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)

	possible_codes := []string{
		data.IATACode,
		data.ICAOCode,
		str_wofid,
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
