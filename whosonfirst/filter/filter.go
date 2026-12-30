package filter

import (
	"context"
	"fmt"

	"github.com/sfomuseum/go-sfomuseum/v2/internal/parallel"
	"github.com/whosonfirst/go-reader/v2"
	"github.com/whosonfirst/go-whosonfirst/v5/feature/properties"
	wof_reader "github.com/whosonfirst/go-whosonfirst/v5/reader"
)

// FilterByLastModified keeps IDs missing from the target or newer at the source.
func FilterByLastModified(ctx context.Context, source_r reader.Reader, target_r reader.Reader, ids ...int64) ([]int64, error) {

	keep, err := parallel.Map(ctx, ids, func(id int64) (bool, error) {

		target, err := wof_reader.LoadBytes(ctx, target_r, id)

		if err != nil {
			return true, ctx.Err()
		}

		source, err := wof_reader.LoadBytes(ctx, source_r, id)

		if err != nil {
			return false, fmt.Errorf("Failed to load %d from source, %w", id, err)
		}

		return properties.LastModified(source) > properties.LastModified(target), nil
	})

	if err != nil {
		return nil, fmt.Errorf("Failed to filter IDs, %w", err)
	}

	filtered := make([]int64, 0)

	for i, id := range ids {
		if keep[i] {
			filtered = append(filtered, id)
		}
	}

	return filtered, nil
}
