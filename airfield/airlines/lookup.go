package airlines

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/aaronland/go-roster/v2"
	"github.com/sfomuseum/go-sfomuseum/v2/airfield"
)

// AirlinesLookup defines the interface for airline lookup tables.
type AirlinesLookup interface {
	airfield.Lookup
	// FindAirline(context.Context, string) ([]*Airline, error)
}

func init() {
	ctx := context.Background()
	airfield.RegisterLookup(ctx, "airlines", newLookup)
}

func newLookup(ctx context.Context, uri string) (airfield.Lookup, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	// Rewrite airlines://sfomuseum/github as sfomuseum://github

	u.Scheme = u.Host
	u.Host = ""

	path := strings.TrimLeft(u.Path, "/")
	p := strings.Split(path, "/")

	if len(p) > 0 {
		u.Host = p[0]
		u.Path = strings.Join(p[1:], "/")
	}

	return NewAirlinesLookup(ctx, u.String())
}

var airlines_lookup_roster = roster.NewRegistry[AirlinesLookup]()

// AirlinesLookupInitializationFunc creates a new AirlinesLookup instance from a URI.
type AirlinesLookupInitializationFunc = roster.Factory[AirlinesLookup]

// RegisterAirlinesLookup registers init_func for scheme in the airlines lookup registry.
func RegisterAirlinesLookup(ctx context.Context, scheme string, init_func AirlinesLookupInitializationFunc) error {
	return airlines_lookup_roster.Register(ctx, scheme, init_func)
}

// NewAirlinesLookup creates a new AirlinesLookup instance using the factory registered for the scheme in uri.
func NewAirlinesLookup(ctx context.Context, uri string) (AirlinesLookup, error) {
	return airlines_lookup_roster.New(ctx, uri)
}
