package flysfo

import (
	"context"
	"encoding/json/jsontext"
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

// FlySFOLookupFunc populates the lookup table when invoked.
type FlySFOLookupFunc func(context.Context)

// FlySFOLookup implements airlines.AirlinesLookup backed by FlySFO airline data.
type FlySFOLookup struct {
	index lookup.Index[Airline]
	airlines.AirlinesLookup
}

func init() {
	ctx := context.Background()
	airlines.RegisterAirlinesLookup(ctx, "flysfo", NewFlySFOLookup)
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

		lookup_func := NewFlySFOLookupFuncWithReader(ctx, rsp.Body)
		return NewFlySFOLookupWithLookupFunc(ctx, lookup_func)

	default:

		l := &FlySFOLookup{}
		err = embedded.Load(ctx, &l.index, func() error {
			fs := data.FS
			fh, err := fs.Open(DATA_JSON)

			if err != nil {
				return fmt.Errorf("Failed to load local precompiled data, %w", err)
			}

			return l.index.Build(ctx, NewFlySFOLookupFuncWithReader(ctx, fh), lookupCodes)
		})

		if err != nil {
			return nil, err
		}

		return l, nil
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
		return lookup.Rows[Airline](nil, err)
	}

	return NewFlySFOLookupFuncWithAirlines(ctx, airlines_list)
}

// NewFlySFOLookupFuncWithAirlines returns a FlySFOLookupFunc that populates the lookup table
// with airlines_list when invoked.
func NewFlySFOLookupFuncWithAirlines(ctx context.Context, airlines_list []*Airline) FlySFOLookupFunc {

	return lookup.Rows(airlines_list, nil)
}

// NewFlySFOLookupWithLookupFunc returns an airlines.AirlinesLookup instance initialized using lookup_func.
func NewFlySFOLookupWithLookupFunc(ctx context.Context, lookup_func FlySFOLookupFunc) (airlines.AirlinesLookup, error) {

	l := &FlySFOLookup{}
	err := l.index.Build(ctx, lookup_func, lookupCodes)

	if err != nil {
		return nil, err
	}

	return l, nil
}

// Find returns all *Airline records matching code (IATA, ICAO, or Who's On First ID),
// or airlines.NotFound if no matching records exist.
func (l *FlySFOLookup) Find(ctx context.Context, code string) ([]any, error) {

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
func (l *FlySFOLookup) Append(ctx context.Context, data any) error {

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

	possible_codes := []string{
		data.IATACode,
		data.ICAOCode,
		str_wofid,
	}

	return possible_codes
}
