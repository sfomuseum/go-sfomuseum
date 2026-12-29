package georeference

import (
	"context"
)

// RemoveAllReferences removes all georeference records associated with 'depiction_id' and updates its parent subject.
func RemoveAllReferences(ctx context.Context, opts *AssignReferencesOptions, depiction_id int64) ([]byte, error) {
	return AssignReferences(ctx, opts, depiction_id)
}
