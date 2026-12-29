package export

import (
	"context"

	wof_export "github.com/whosonfirst/go-whosonfirst/v5/export"
)

// SFOMuseumExporter implements the github.com/whosonfirst/go-whosonfirst/v5/export.Exporter interface
// for SFO Museum GeoJSON features.
type SFOMuseumExporter struct {
	wof_export.Exporter
}

func init() {

	ctx := context.Background()

	err := wof_export.RegisterExporter(ctx, "sfomuseum", NewSFOMuseumExporter)

	if err != nil {
		panic(err)
	}
}

// NewSFOMuseumExporter returns a new SFOMuseumExporter instance.
func NewSFOMuseumExporter(ctx context.Context, uri string) (wof_export.Exporter, error) {
	ex := &SFOMuseumExporter{}
	return ex, nil
}

// Export prepares feature with PrepareFeature and exports it using
// github.com/whosonfirst/go-whosonfirst/v5/export.Export.
func (ex *SFOMuseumExporter) Export(ctx context.Context, feature []byte) (bool, []byte, error) {

	feature, err := PrepareFeature(ctx, feature)

	if err != nil {
		return false, nil, err
	}

	return wof_export.Export(ctx, feature)
}
