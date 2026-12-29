package geotag

import (
	"github.com/sfomuseum/go-geojson-geotag/v2"
)

// Depiction is a struct defining properties for updating geotagging information in a depiction and its parent subject.
type Depiction struct {
	// DepictionId is the unique numeric identifier of the depiction being geotagged.
	DepictionId int64 `json:"depiction_id"`
	// Feature is the GeoJSON Feature containing geotagging information.
	Feature *geotag.GeotagFeature `json:"feature"`
}
