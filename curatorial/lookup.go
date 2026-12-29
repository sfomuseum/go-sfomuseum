package curatorial

import (
	"context"

	"github.com/aaronland/go-roster/v2"
)

type Lookup interface {
	Find(context.Context, string) ([]any, error)
	Append(context.Context, any) error
}

var lookup_roster = roster.NewRegistry[Lookup]()

type LookupInitializationFunc = roster.Factory[Lookup]

func RegisterLookup(ctx context.Context, scheme string, init_func LookupInitializationFunc) error {
	return lookup_roster.Register(ctx, scheme, init_func)
}

func NewLookup(ctx context.Context, uri string) (Lookup, error) {
	return lookup_roster.New(ctx, uri)
}

func LookupSchemes() []string {
	ctx := context.Background()
	return lookup_roster.Schemes(ctx)
}
