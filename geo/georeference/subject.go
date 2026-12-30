package georeference

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geojson"
	"github.com/sfomuseum/go-sfomuseum/v2/geo"
	"github.com/sfomuseum/go-sfomuseum/v2/geo/geometry"
	"github.com/sfomuseum/go-sfomuseum/v2/internal/parallel"
	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-reader/v2"
	"github.com/whosonfirst/go-whosonfirst/v5/export"
	wof_geometry "github.com/whosonfirst/go-whosonfirst/v5/feature/geometry"
	"github.com/whosonfirst/go-whosonfirst/v5/feature/properties"
	wof_reader "github.com/whosonfirst/go-whosonfirst/v5/reader"
)

// SkipListItem supplies an in-flight replacement for a stored depiction.
type SkipListItem struct {
	Geometry orb.Geometry
	Depicted []map[string]any
}

// RecompileGeorefencesForSubjectOptions configures subject aggregation.
type RecompileGeorefencesForSubjectOptions struct {
	DepictionReader          reader.Reader
	WhosOnFirstReader        reader.Reader
	SFOMuseumReader          reader.Reader
	DefaultGeometryFeatureId int64
	SkipList                 map[int64]*SkipListItem
}

// RecompileGeorefencesForSubject rebuilds subject references and geometry from its depictions.
func RecompileGeorefencesForSubject(ctx context.Context, opts *RecompileGeorefencesForSubjectOptions, subject_body []byte) (bool, []byte, error) {

	_, err := properties.Id(subject_body)

	if err != nil {
		return false, nil, fmt.Errorf("Failed to derive subject ID, %w", err)
	}

	image_ids := make([]int64, 0)
	tagged := make(map[int64]bool)

	for _, key := range []string{"millsfield:images", geo.RESERVED_GEOTAG_DEPICTIONS} {
		for _, r := range gjson.GetBytes(subject_body, "properties."+key).Array() {
			id := r.Int()
			image_ids = append(image_ids, id)
			if key == geo.RESERVED_GEOTAG_DEPICTIONS {
				tagged[id] = true
			}
		}
	}

	for id := range opts.SkipList {
		image_ids = append(image_ids, id)
	}

	slices.Sort(image_ids)
	image_ids = slices.Compact(image_ids)

	images, err := parallel.Map(ctx, image_ids, func(id int64) (*SkipListItem, error) {

		item, ok := opts.SkipList[id]

		if ok {
			if item == nil {
				return nil, fmt.Errorf("Missing replacement for image %d", id)
			}
			return item, nil
		}

		body, err := wof_reader.LoadBytes(ctx, opts.DepictionReader, id)

		if err != nil {
			return nil, fmt.Errorf("Failed to read image %d, %w", id, err)
		}

		item = &SkipListItem{}

		for _, ref := range depictionReferences(body) {
			item.Depicted = append(item.Depicted, ref.depicted())
		}

		if len(item.Depicted) > 0 || tagged[id] {
			geom, err := wof_geometry.Geometry(body)

			if err != nil {
				return nil, fmt.Errorf("Failed to derive geometry for image %d, %w", id, err)
			}

			if geom != nil {
				item.Geometry = geom.Geometry()
			}
		}

		return item, nil
	})

	if err != nil {
		return false, nil, fmt.Errorf("Failed to aggregate images, %w", err)
	}

	depicted := make(map[string][]int64)
	depictions := make([]int64, 0)
	place_ids := make([]int64, 0)
	geoms := make([]orb.Geometry, 0)

	for i, image := range images {

		id := image_ids[i]
		has_refs := false

		for _, ref := range image.Depicted {
			label, ok_label := ref[geo.RESERVED_GEOREFERENCE_LABEL].(string)
			ids, ok_ids := ref[geo.RESERVED_WOF_DEPICTS].([]int64)

			if !ok_label || label == "" || !ok_ids {
				return false, nil, fmt.Errorf("Invalid georeference for image %d", id)
			}

			for _, place_id := range ids {
				has_refs = true
				if !slices.Contains(depicted[label], place_id) {
					depicted[label] = append(depicted[label], place_id)
				}
				if !slices.Contains(place_ids, place_id) {
					place_ids = append(place_ids, place_id)
				}
			}
		}

		if has_refs {
			depictions = append(depictions, id)
		}

		// A removed image's fallback point is not evidence for the subject.
		if has_refs || tagged[id] {
			if image.Geometry == nil {
				return false, nil, fmt.Errorf("Missing geometry for image %d", id)
			}
			geoms = append(geoms, image.Geometry)
		}
	}

	places, err := loadPlaces(ctx, opts.WhosOnFirstReader, place_ids)

	if err != nil {
		return false, nil, err
	}

	belongsto, hiers, err := aggregatePlaces(place_ids, places)

	if err != nil {
		return false, nil, err
	}

	var subject_geom orb.Geometry

	if len(geoms) == 0 {
		subject_geom, hiers, err = defaultGeometry(ctx, opts.SFOMuseumReader, opts.DefaultGeometryFeatureId)
	} else {
		subject_geom, err = geometry.DeriveMultiPointFromGeoms(ctx, geoms...)
	}

	if err != nil {
		return false, nil, fmt.Errorf("Failed to derive subject geometry, %w", err)
	}

	updates := map[string]any{
		"properties.src:geom":                                "sfomuseum",
		"properties.wof:hierarchy":                           hiers,
		"properties." + geo.RESERVED_GEOREFERENCE_DEPICTED:   depicted,
		"properties." + geo.RESERVED_GEOREFERENCE_DEPICTIONS: depictions,
		"properties." + geo.RESERVED_GEOREFERENCE_BELONGSTO:  belongsto,
		"geometry": geojson.NewGeometry(subject_geom),
	}

	changed, body, err := export.AssignPropertiesIfChanged(ctx, subject_body, updates)

	if err != nil {
		return false, nil, fmt.Errorf("Failed to assign subject properties, %w", err)
	}

	if changed {
		body, err = export.AssignProperties(ctx, body, map[string]any{
			"properties." + geo.RESERVED_GEOREFERENCE_LASTMODIFIED: time.Now().Unix(),
		})

		if err != nil {
			return false, nil, fmt.Errorf("Failed to assign subject timestamp, %w", err)
		}
	}

	return changed, body, nil
}
