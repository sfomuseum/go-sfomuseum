package importer

import (
	"context"
)

// NULL_SCHEME is the URI scheme registered for NullImporter.
const NULL_SCHEME string = "null"

// NullImporter implements Importer as a no-op that ignores all import requests.
type NullImporter struct {
	Importer
}

func init() {
	ctx := context.Background()
	RegisterImporter(ctx, NULL_SCHEME, NewNullImporter)
}

// NewNullImporter returns a new NullImporter.
func NewNullImporter(ctx context.Context, uri string) (Importer, error) {

	i := &NullImporter{}
	return i, nil
}

// ImportIDs is a no-op that returns nil.
func (i *NullImporter) ImportIDs(ctx context.Context, ids ...int64) error {
	return nil
}
