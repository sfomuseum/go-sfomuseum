package aircraft

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/aaronland/go-roster/v2"
	"github.com/sfomuseum/go-sfomuseum/v2/airfield"
)

// AircraftLookup defines the interface for aircraft lookup tables.
type AircraftLookup interface {
	airfield.Lookup
}

func init() {
	ctx := context.Background()
	airfield.RegisterLookup(ctx, "aircraft", newAircraftLookup)
}

// Private method for airfield.RegisterLookup
func newAircraftLookup(ctx context.Context, uri string) (airfield.Lookup, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	// Rewrite aircraft://sfomuseum/github as sfomuseum://github

	u.Scheme = u.Host
	u.Host = ""

	path := strings.TrimLeft(u.Path, "/")
	p := strings.Split(path, "/")

	if len(p) > 0 {
		u.Host = p[0]
		u.Path = strings.Join(p[1:], "/")
	}

	return NewAircraftLookup(ctx, u.String())
}

var aircraft_lookup_roster = roster.NewRegistry[AircraftLookup]()

// AircraftLookupInitializationFunc creates a new AircraftLookup instance from a URI.
type AircraftLookupInitializationFunc = roster.Factory[AircraftLookup]

// RegisterAircraftLookup registers init_func for scheme in the aircraft lookup registry.
func RegisterAircraftLookup(ctx context.Context, scheme string, init_func AircraftLookupInitializationFunc) error {
	return aircraft_lookup_roster.Register(ctx, scheme, init_func)
}

// NewAircraftLookup creates a new AircraftLookup instance using the factory registered for the scheme in uri.
func NewAircraftLookup(ctx context.Context, uri string) (AircraftLookup, error) {
	return aircraft_lookup_roster.New(ctx, uri)
}
