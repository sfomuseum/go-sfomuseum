package whosonfirst

import (
	"context"
	"fmt"

	"github.com/sfomuseum/go-sfomuseum/v2/whosonfirst/custom"
	"github.com/whosonfirst/go-whosonfirst/v5/fetch"
)

// ImportFeatureOptions contains configuration options for ImportFeatures.
type ImportFeatureOptions struct {
	// Fetcher is the github.com/whosonfirst/go-whosonfirst/v5/fetch.Fetcher used to retrieve Who's On First records.
	Fetcher *fetch.Fetcher
	// BelongsTo is the list of ancestor placetypes to fetch alongside each requested ID.
	BelongsTo []string
	// PropertiesOptions configures how SFO Museum-specific properties are applied to fetched records.
	PropertiesOptions *custom.SFOMuseumPropertiesOptions
}

// ImportFeatures fetches the Who's On First records identified by ids (and any configured BelongsTo
// ancestors), flushes the data writer, and applies SFO Museum-specific properties to each fetched record.
func ImportFeatures(ctx context.Context, opts *ImportFeatureOptions, ids ...int64) error {

	for _, id := range ids {

		fetched_ids, err := opts.Fetcher.FetchIDs(ctx, []int64{id}, opts.BelongsTo...)

		if err != nil {
			return fmt.Errorf("Failed to fetch IDs, %v", err)
		}

		// Flush data so that it can be found below

		err = opts.PropertiesOptions.DataWriter.Flush(ctx)

		if err != nil {
			return fmt.Errorf("Failed to flush data writer, %w", err)
		}

		err = custom.ApplySFOMuseumProperties(ctx, opts.PropertiesOptions, fetched_ids...)

		if err != nil {
			return fmt.Errorf("Failed to apply SFO Museum properties, %v", err)
		}

		// No need to do this
		// err = opts.PropertiesWriter.Flush(ctx)
	}

	return nil
}
