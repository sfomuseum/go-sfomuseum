package icao

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	_ "log"
	"net/http"
	"net/url"
	"strings"

	"github.com/sfomuseum/go-sfomuseum/v2/airfield/aircraft"
	"github.com/sfomuseum/go-sfomuseum/v2/airfield/data"
	"github.com/sfomuseum/go-sfomuseum/v2/internal/lookup"
)

var embedded lookup.Cache[Aircraft]

// ICAOLookupFunc populates the lookup table when invoked.
type ICAOLookupFunc func(context.Context)

// ICAOLookup implements aircraft.AircraftLookup backed by ICAO aircraft data.
type ICAOLookup struct {
	index lookup.Index[Aircraft]
	aircraft.AircraftLookup
}

func init() {
	ctx := context.Background()
	aircraft.RegisterAircraftLookup(ctx, "icao", NewICAOLookup)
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
		source = strings.TrimPrefix(u.Path, "/")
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

		l := &ICAOLookup{}
		err = embedded.Load(ctx, &l.index, func() error {
			fs := data.FS
			fh, err := fs.Open(DATA_JSON)

			if err != nil {
				return fmt.Errorf("Failed to load local precompiled data, %w", err)
			}

			return l.index.Build(ctx, NewICAOLookupFuncWithReader(ctx, fh), lookupCodes)
		})

		if err != nil {
			return nil, err
		}

		return l, nil
	}
}

// NewICAOLookupFuncWithReader returns an ICAOLookupFunc that decodes JSON aircraft data from r
// and populates the lookup table when invoked. r is closed when the returned function runs.
func NewICAOLookupFuncWithReader(ctx context.Context, r io.ReadCloser) ICAOLookupFunc {

	lookup_func := func(ctx context.Context) {

		defer r.Close()

		var aircraft []*Aircraft

		err := json.UnmarshalRead(r, &aircraft)

		lookup.Rows(aircraft, err)(ctx)
	}

	return lookup_func
}

// NewICAOLookupWithLookupFunc returns an aircraft.AircraftLookup instance initialized using lookup_func.
func NewICAOLookupWithLookupFunc(ctx context.Context, lookup_func ICAOLookupFunc) (aircraft.AircraftLookup, error) {

	l := &ICAOLookup{}
	err := l.index.Build(ctx, lookup_func, lookupCodes)

	if err != nil {
		return nil, err
	}

	return l, nil
}

// Find returns all *Aircraft records matching code (designator or manufacturer code),
// or aircraft.NotFound if no matching records exist.
func (l *ICAOLookup) Find(ctx context.Context, code string) ([]any, error) {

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
func (l *ICAOLookup) Append(ctx context.Context, data any) error {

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

	possible_codes := []string{
		data.Designator,
		data.ManufacturerCode,
	}

	return possible_codes
}
