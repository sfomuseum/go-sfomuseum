package airports

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/aaronland/go-roster/v2"
	"github.com/sfomuseum/go-sfomuseum/v2/airfield"
)

// AirportsLookup defines the interface for airport lookup tables.
type AirportsLookup interface {
	airfield.Lookup
	// FindAirport(context.Context, string) ([]*Airport, error)
}

func init() {
	ctx := context.Background()
	airfield.RegisterLookup(ctx, "airports", newLookup)
}

func newLookup(ctx context.Context, uri string) (airfield.Lookup, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	// Rewrite airports://sfomuseum/github as sfomuseum://github

	u.Scheme = u.Host
	u.Host = ""

	path := strings.TrimLeft(u.Path, "/")
	p := strings.Split(path, "/")

	if len(p) > 0 {
		u.Host = p[0]
		u.Path = strings.Join(p[1:], "/")
	}

	slog.Debug("Create new airports lookup", "input uri", uri, "final uri", u.String())
	return NewAirportsLookup(ctx, u.String())
}

var airports_lookup_roster = roster.NewRegistry[AirportsLookup]()

// AirportsLookupInitializationFunc creates a new AirportsLookup instance from a URI.
type AirportsLookupInitializationFunc = roster.Factory[AirportsLookup]

// RegisterAirportsLookup registers init_func for scheme in the airports lookup registry.
func RegisterAirportsLookup(ctx context.Context, scheme string, init_func AirportsLookupInitializationFunc) error {
	return airports_lookup_roster.Register(ctx, scheme, init_func)
}

// NewAirportsLookup creates a new AirportsLookup instance using the factory registered for the scheme in uri.
func NewAirportsLookup(ctx context.Context, uri string) (AirportsLookup, error) {
	return airports_lookup_roster.New(ctx, uri)
}
