package geometry

import (
	"context"
	"fmt"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/planar"
	"github.com/sfomuseum/go-sfomuseum/v2/internal/parallel"
	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-reader/v2"
	"github.com/whosonfirst/go-whosonfirst/v5/feature/geometry"
	wof_reader "github.com/whosonfirst/go-whosonfirst/v5/reader"
)

// DeriveMultiPointFromIds derives unique coordinates in input order, preferring
// explicit geotag or label coordinates over a feature's geometry.
func DeriveMultiPointFromIds(ctx context.Context, r reader.Reader, ids ...int64) (orb.Geometry, error) {

	geoms, err := parallel.Map(ctx, ids, func(id int64) (orb.Geometry, error) {

		body, err := wof_reader.LoadBytes(ctx, r, id)

		if err != nil {
			return nil, fmt.Errorf("Failed to read %d, %w", id, err)
		}

		for _, prefix := range []string{"geotag", "lbl"} {

			lat := gjson.GetBytes(body, "properties."+prefix+":latitude")
			lon := gjson.GetBytes(body, "properties."+prefix+":longitude")

			if lat.Exists() && lon.Exists() {
				return orb.Point{lon.Float(), lat.Float()}, nil
			}
		}

		geom, err := geometry.Geometry(body)

		if err != nil {
			return nil, fmt.Errorf("Failed to derive geometry for %d, %w", id, err)
		}

		if geom == nil {
			return nil, fmt.Errorf("Missing geometry for %d", id)
		}

		return geom.Geometry(), nil
	})

	if err != nil {
		return nil, err
	}

	return DeriveMultiPointFromGeoms(ctx, geoms...)
}

// DeriveMultiPointFromGeoms preserves individual MultiPoint coordinates and
// uses the planar centroid of each other geometry.
func DeriveMultiPointFromGeoms(ctx context.Context, geoms ...orb.Geometry) (orb.Geometry, error) {

	points := make(orb.MultiPoint, 0)

	for _, geom := range geoms {

		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		if geom == nil {
			return nil, fmt.Errorf("Missing geometry")
		}

		mp, ok := geom.(orb.MultiPoint)

		if !ok {
			pt, _ := planar.CentroidArea(geom)
			mp = orb.MultiPoint{pt}
		}

		for _, pt := range mp {
			points = AddPointIfNotExist(points, pt)
		}
	}

	return points, nil
}
