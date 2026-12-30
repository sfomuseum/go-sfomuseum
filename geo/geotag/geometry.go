package geotag

import (
	"context"
	"fmt"
	"slices"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geojson"
	"github.com/sfomuseum/go-sfomuseum/v2/geo"
	"github.com/sfomuseum/go-sfomuseum/v2/geo/geometry"
	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-reader/v2"
	wof_reader "github.com/whosonfirst/go-whosonfirst/v5/reader"
)

// DeriveGeoreferenceCoordsOptions configures options for DeriveGeoreferenceCoords.
type DeriveGeoreferenceCoordsOptions struct {
	// WhosOnFirstReader is a whosonfirst/go-reader/v2.Reader instance used to load Who's On First records.
	WhosOnFirstReader reader.Reader
}

// DeriveGeometryForDepictionOptions configures options for DeriveGeometryForDepiction.
type DeriveGeometryForDepictionOptions struct {
	// WhosOnFirstReader is a whosonfirst/go-reader/v2.Reader instance used to load Who's On First records.
	WhosOnFirstReader reader.Reader
}

// DeriveGeometryForSubjectOptions configures options for DeriveGeometryForSubject.
type DeriveGeometryForSubjectOptions struct {
	// WhosOnFirstReader is a whosonfirst/go-reader/v2.Reader instance used to load Who's On First records.
	WhosOnFirstReader reader.Reader
	// DepictionReader is a whosonfirst/go-reader/v2.Reader instance used to load depiction records.
	DepictionReader reader.Reader
}

// DeriveGeoreferenceCoords resolves the places in georef:depicted, not image IDs.
func DeriveGeoreferenceCoords(ctx context.Context, opts *DeriveGeoreferenceCoordsOptions, body []byte) (orb.MultiPoint, error) {

	// Note: Defining this as *orb.MultiPoint makes all the slice.Contains stuff below sad.
	coords := orb.MultiPoint(make([]orb.Point, 0))

	georef_rsp := gjson.GetBytes(body, "properties."+geo.RESERVED_GEOREFERENCE_DEPICTED)
	georef_ids := make([]int64, 0)

	// Subjects group IDs by label; depictions store an array of labeled references.
	georef_rsp.ForEach(func(key, ids_rsp gjson.Result) bool {

		if georef_rsp.IsArray() {
			ids_rsp = ids_rsp.Get(geo.RESERVED_WOF_DEPICTS)
		}

		for _, id_rsp := range ids_rsp.Array() {

			id := id_rsp.Int()

			if !slices.Contains(georef_ids, id) {
				georef_ids = append(georef_ids, id)
			}
		}

		return true
	})

	if len(georef_ids) > 0 {

		geom, err := geometry.DeriveMultiPointFromIds(ctx, opts.WhosOnFirstReader, georef_ids...)

		if err != nil {
			return nil, fmt.Errorf("Failed to derive multipoint geometry for subject, %w", err)
		}

		coords = geom.(orb.MultiPoint)
	}

	return coords, nil
}

// DeriveGeometryForDepiction returns a Point, MultiPoint, or nil GeoJSON geometry derived from a depiction's georeference and geotag camera coordinates.
func DeriveGeometryForDepiction(ctx context.Context, opts *DeriveGeometryForDepictionOptions, body []byte) (*geojson.Geometry, error) {

	georef_opts := &DeriveGeoreferenceCoordsOptions{
		WhosOnFirstReader: opts.WhosOnFirstReader,
	}

	coords, err := DeriveGeoreferenceCoords(ctx, georef_opts, body)

	if err != nil {
		return nil, fmt.Errorf("Failed to derive georeference coordinates, %w", err)
	}

	lat_rsp := gjson.GetBytes(body, "properties.geotag:camera_latitude")
	lon_rsp := gjson.GetBytes(body, "properties.geotag:camera_longitude")

	if lat_rsp.Exists() && lon_rsp.Exists() {

		lat := lat_rsp.Float()
		lon := lon_rsp.Float()

		pt := orb.Point([2]float64{lon, lat})

		if !slices.Contains(coords, pt) {
			coords = append(coords, pt)
		}
	}

	switch len(coords) {
	case 0:
		return nil, nil
	case 1:
		new_pt := orb.Point(coords[0])
		new_geom := geojson.NewGeometry(new_pt)
		return new_geom, nil
	default:
		new_mp := orb.MultiPoint(coords)
		new_geom := geojson.NewGeometry(new_mp)
		return new_geom, nil
	}
}

// DeriveGeometryForSubject returns a Point, MultiPoint, or nil GeoJSON geometry derived from a subject's georeference coordinates and its geotagged depictions' camera coordinates.
func DeriveGeometryForSubject(ctx context.Context, opts *DeriveGeometryForSubjectOptions, body []byte) (*geojson.Geometry, error) {
	return deriveSubject(ctx, opts, body, nil, nil)
}

func deriveSubject(ctx context.Context, opts *DeriveGeometryForSubjectOptions, body []byte, removed *int64, updates map[string]any) (*geojson.Geometry, error) {

	georef_opts := &DeriveGeoreferenceCoordsOptions{
		WhosOnFirstReader: opts.WhosOnFirstReader,
	}

	coords, err := DeriveGeoreferenceCoords(ctx, georef_opts, body)

	if err != nil {
		return nil, fmt.Errorf("Failed to derive georeference coordinates, %w", err)
	}

	geotag_path := fmt.Sprintf("properties.%s", geo.RESERVED_GEOTAG_DEPICTIONS)
	geotag_rsp := gjson.GetBytes(body, geotag_path)
	remaining := make([]int64, 0)
	parents := make(map[string][]int64)

	for _, id_rsp := range geotag_rsp.Array() {

		depiction_id := id_rsp.Int()

		if removed != nil && depiction_id == *removed || slices.Contains(remaining, depiction_id) {
			continue
		}

		remaining = append(remaining, depiction_id)
		depiction_body, err := wof_reader.LoadBytes(ctx, opts.DepictionReader, depiction_id)

		if err != nil {
			return nil, fmt.Errorf("Failed to load record for depiction (%d), %w", depiction_id, err)
		}

		if updates != nil {
			for _, key := range []string{"geotag:whosonfirst_camera", "geotag:whosonfirst_target", geo.RESERVED_GEOTAG_BELONGSTO} {
				path := "properties." + key
				for _, value := range gjson.GetBytes(depiction_body, path).Array() {
					id := value.Int()
					if id >= 0 && !slices.Contains(parents[path], id) {
						parents[path] = append(parents[path], id)
					}
				}
			}
		}

		lat_rsp := gjson.GetBytes(depiction_body, "properties.geotag:camera_latitude")
		lon_rsp := gjson.GetBytes(depiction_body, "properties.geotag:camera_longitude")

		if lat_rsp.Exists() && lon_rsp.Exists() {

			lat := lat_rsp.Float()
			lon := lon_rsp.Float()

			pt := orb.Point([2]float64{lon, lat})

			if !slices.Contains(coords, pt) {
				coords = append(coords, pt)
			}
		}
	}

	if updates != nil && len(remaining) > 0 {
		updates[geotag_path] = remaining
		for path, ids := range parents {
			updates[path] = ids
		}
	}

	switch len(coords) {
	case 0:
		return nil, nil
	case 1:
		new_pt := orb.Point(coords[0])
		new_geom := geojson.NewGeometry(new_pt)
		return new_geom, nil
	default:
		new_mp := orb.MultiPoint(coords)
		new_geom := geojson.NewGeometry(new_mp)
		return new_geom, nil
	}
}
