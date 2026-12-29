package flights

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/aaronland/go-roster/v2"
	"github.com/sfomuseum/go-sfomuseum/v2/airfield"
)

// FlightsLookup defines the interface for flight lookup tables.
type FlightsLookup interface {
	airfield.Lookup
	// FindFlight(context.Context, string) ([]*Flight, error)
}

func init() {
	ctx := context.Background()
	airfield.RegisterLookup(ctx, "flights", newLookup)
}

func newLookup(ctx context.Context, uri string) (airfield.Lookup, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	// Rewrite flights://sfomuseum/github as sfomuseum://github

	u.Scheme = u.Host
	u.Host = ""

	path := strings.TrimLeft(u.Path, "/")
	p := strings.Split(path, "/")

	if len(p) > 0 {
		u.Host = p[0]
		u.Path = strings.Join(p[1:], "/")
	}

	return NewFlightsLookup(ctx, u.String())
}

var flights_lookup_roster = roster.NewRegistry[FlightsLookup]()

// FlightsLookupInitializationFunc creates a new FlightsLookup instance from a URI.
type FlightsLookupInitializationFunc = roster.Factory[FlightsLookup]

// RegisterFlightsLookup registers init_func for scheme in the flights lookup registry.
func RegisterFlightsLookup(ctx context.Context, scheme string, init_func FlightsLookupInitializationFunc) error {
	return flights_lookup_roster.Register(ctx, scheme, init_func)
}

// NewFlightsLookup creates a new FlightsLookup instance using the factory registered for the scheme in uri.
func NewFlightsLookup(ctx context.Context, uri string) (FlightsLookup, error) {
	return flights_lookup_roster.New(ctx, uri)
}
