package georeference

import (
	"context"
)

// AddReferences assigns the given georeference records to 'depiction_id' and its parent subject.
func AddReferences(ctx context.Context, opts *AssignReferencesOptions, depiction_id int64, refs ...*Reference) ([]byte, error) {
	return AssignReferences(ctx, opts, depiction_id, refs...)
}
