package airfield

import (
	"context"

	"github.com/aaronland/go-roster/v2"
)

// Lookup defines the interface for finding and appending records in an airfield lookup table.
type Lookup interface {
	// Find returns all records matching code.
	Find(context.Context, string) ([]any, error)
	// Append adds a record to the lookup table.
	Append(context.Context, any) error
}

var lookup_roster = roster.NewRegistry[Lookup]()

// LookupInitializationFunc creates a new Lookup instance from a URI.
type LookupInitializationFunc = roster.Factory[Lookup]

// RegisterLookup registers init_func for scheme in the airfield lookup registry.
func RegisterLookup(ctx context.Context, scheme string, init_func LookupInitializationFunc) error {
	return lookup_roster.Register(ctx, scheme, init_func)
}

// NewLookup creates a new Lookup instance using the factory registered for the scheme in uri.
func NewLookup(ctx context.Context, uri string) (Lookup, error) {
	return lookup_roster.New(ctx, uri)
}
