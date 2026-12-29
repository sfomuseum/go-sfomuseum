package importer

import (
	"context"

	"github.com/aaronland/go-roster/v2"
)

// Importer defines the interface for importing Who's On First records by ID.
type Importer interface {
	// ImportIDs imports the records identified by the given Who's On First IDs.
	ImportIDs(context.Context, ...int64) error
}

var importer_roster = roster.NewRegistry[Importer]()

// ImporterInitializationFunc is a function defined by individual importer package and used to create
// an instance of that importer
type ImporterInitializationFunc = roster.Factory[Importer]

// RegisterImporter registers 'scheme' as a key pointing to 'init_func' in an internal lookup table
// used to create new `Importer` instances by the `NewImporter` method.
func RegisterImporter(ctx context.Context, scheme string, init_func ImporterInitializationFunc) error {
	return importer_roster.Register(ctx, scheme, init_func)
}

// NewImporter returns a new `Importer` instance configured by 'uri'. The value of 'uri' is parsed
// as a `url.URL` and its scheme is used as the key for a corresponding `ImporterInitializationFunc`
// function used to instantiate the new `Importer`. It is assumed that the scheme (and initialization
// function) have been registered by the `RegisterImporter` method.
func NewImporter(ctx context.Context, uri string) (Importer, error) {
	return importer_roster.New(ctx, uri)
}

// Schemes returns the list of schemes that have been registered.
func Schemes() []string {
	ctx := context.Background()
	return importer_roster.Schemes(ctx)
}
