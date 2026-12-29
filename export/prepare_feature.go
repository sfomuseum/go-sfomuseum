package export

import (
	"context"

	"github.com/sfomuseum/go-sfomuseum/v2/export/properties"
)

// PrepareFeature normalizes SFO Museum-specific properties on a GeoJSON feature prior to export.
// It ensures placetype, `sfomuseum:is_sfo`, `sfo:level`, and `wof:depicts` properties are populated.
func PrepareFeature(ctx context.Context, feature []byte) ([]byte, error) {

	var err error

	feature, err = properties.EnsurePlacetype(feature)

	if err != nil {
		return nil, err
	}

	feature, err = properties.EnsureIsSFO(feature)

	if err != nil {
		return nil, err
	}

	feature, err = properties.EnsureSFOLevel(feature)

	if err != nil {
		return nil, err
	}

	feature, err = properties.EnsureWOFDepicts(feature)

	if err != nil {
		return nil, err
	}

	return feature, nil
}
