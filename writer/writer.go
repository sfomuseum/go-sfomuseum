package writer

import (
	"context"
	"fmt"

	"github.com/paulmach/orb/geojson"
	_ "github.com/sfomuseum/go-sfomuseum/v2/export"
	"github.com/whosonfirst/go-whosonfirst/v5/export"
	wof_writer "github.com/whosonfirst/go-whosonfirst/v5/writer"
	go_writer "github.com/whosonfirst/go-writer/v3"
)

// WriteFeature serializes and writes 'f' using 'wr' with an SFO Museum-specific
// github.com/whosonfirst/go-whosonfirst/v5/export.Exporter instance.
func WriteFeature(ctx context.Context, wr go_writer.Writer, f *geojson.Feature) (int64, error) {

	ex, err := export.NewExporter(ctx, "sfomuseum://")

	if err != nil {
		return -1, fmt.Errorf("Failed to create SFO Museum exporter, %w", err)
	}

	return wof_writer.WriteFeatureWithExporter(ctx, wr, ex, f)
}

// WriteBytes writes 'body' using 'wr' with an SFO Museum-specific
// github.com/whosonfirst/go-whosonfirst/v5/export.Exporter instance.
func WriteBytes(ctx context.Context, wr go_writer.Writer, body []byte) (int64, error) {

	ex, err := export.NewExporter(ctx, "sfomuseum://")

	if err != nil {
		return -1, fmt.Errorf("Failed to create SFO Museum exporter, %w", err)
	}

	return wof_writer.WriteBytesWithExporter(ctx, wr, ex, body)
}
