package icao

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	_ "log"
	"net/http"
	"net/url"
	"slices"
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

// ICAOLookupFunc populates the package lookup table when invoked.
type ICAOLookupFunc func(context.Context)

// ICAOLookup implements aircraft.AircraftLookup backed by ICAO aircraft data.
type ICAOLookup struct {
	aircraft.AircraftLookup
}

func init() {
	ctx := context.Background()
	aircraft.RegisterAircraftLookup(ctx, "icao", NewICAOLookup)

	lookup_idx = int64(0)
}

// NewICAOLookup returns an aircraft.AircraftLookup instance backed by ICAO aircraft data.
// By default it loads precompiled embedded data from DATA_JSON; passing "icao://github" (or "aircraft://icao/github")
// fetches remote data from DATA_GITHUB.
func NewICAOLookup(ctx context.Context, uri string) (aircraft.AircraftLookup, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	// Account for both:
	// airfield.NewLookup(ctx, "aircraft://icao/github")
	// aircraft.NewAircraftLookup(ctx, "icao://github")

	var source string

	switch u.Host {
	case "icao":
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

		lookup_func := NewICAOLookupFuncWithReader(ctx, rsp.Body)
		return NewICAOLookupWithLookupFunc(ctx, lookup_func)

	default:

		fs := data.FS
		fh, err := fs.Open(DATA_JSON)

		if err != nil {
			return nil, fmt.Errorf("Failed to load local precompiled data, %w", err)
		}

		lookup_func := NewICAOLookupFuncWithReader(ctx, fh)
		return NewICAOLookupWithLookupFunc(ctx, lookup_func)
	}
}

// NewICAOLookupFuncWithReader returns an ICAOLookupFunc that decodes JSON aircraft data from r
// and populates the lookup table when invoked. r is closed when the returned function runs.
func NewICAOLookupFuncWithReader(ctx context.Context, r io.ReadCloser) ICAOLookupFunc {

	lookup_func := func(ctx context.Context) {

		defer r.Close()

		var aircraft []*Aircraft

		err := json.UnmarshalRead(r, &aircraft)

		if err != nil {
			lookup_init_err = err
			return
		}

		table := new(sync.Map)

		for _, data := range aircraft {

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

// NewICAOLookupWithLookupFunc returns an aircraft.AircraftLookup instance initialized once using lookup_func.
func NewICAOLookupWithLookupFunc(ctx context.Context, lookup_func ICAOLookupFunc) (aircraft.AircraftLookup, error) {

	fn := func() {
		lookup_func(ctx)
	}

	lookup_init.Do(fn)

	if lookup_init_err != nil {
		return nil, lookup_init_err
	}

	l := ICAOLookup{}
	return &l, nil
}

// Find returns all *Aircraft records matching code (designator or manufacturer code),
// or aircraft.NotFound if no matching records exist.
func (l *ICAOLookup) Find(ctx context.Context, code string) ([]any, error) {

	pointers, ok := lookup_table.Load(code)

	if !ok {
		return nil, aircraft.NotFound{code}
	}

	aircraft := make([]any, 0)

	for _, p := range pointers.([]string) {

		if !strings.HasPrefix(p, "pointer:") {
			return nil, errors.New("Invalid pointer")
		}

		row, ok := lookup_table.Load(p)

		if !ok {
			return nil, errors.New("Invalid pointer")
		}

		aircraft = append(aircraft, row.(*Aircraft))
	}

	return aircraft, nil
}

// Append indexes data (expected to be *Aircraft) into the lookup table.
func (l *ICAOLookup) Append(ctx context.Context, data any) error {
	return appendData(ctx, lookup_table, data.(*Aircraft))
}

func appendData(ctx context.Context, table *sync.Map, data *Aircraft) error {

	idx := atomic.AddInt64(&lookup_idx, 1)

	pointer := fmt.Sprintf("pointer:%d", idx)
	table.Store(pointer, data)

	possible_codes := []string{
		data.Designator,
		data.ManufacturerCode,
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
