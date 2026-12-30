package georeference

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geojson"
	"github.com/sfomuseum/go-sfomuseum/v2/geo"
	"github.com/sfomuseum/go-sfomuseum/v2/geo/alt"
	"github.com/sfomuseum/go-sfomuseum/v2/geo/github"
	geo_writers "github.com/sfomuseum/go-sfomuseum/v2/geo/writers"
	"github.com/sfomuseum/go-sfomuseum/v2/internal/parallel"
	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-reader/v2"
	"github.com/whosonfirst/go-whosonfirst/v5/export"
	"github.com/whosonfirst/go-whosonfirst/v5/feature/properties"
	wof_reader "github.com/whosonfirst/go-whosonfirst/v5/reader"
	"github.com/whosonfirst/go-whosonfirst/v5/uri"
	wof_writer "github.com/whosonfirst/go-whosonfirst/v5/writer"
)

// AssignReferencesOptions configures the separate depiction, subject and place stores.
type AssignReferencesOptions struct {
	DepictionReader          reader.Reader
	SubjectReader            reader.Reader
	WhosOnFirstReader        reader.Reader
	DefaultGeometryFeatureId int64
	Author                   string
	SourceGeomSuffix         string
	DepictionWriterURI       string
	SubjectWriterURI         string
	SFOMuseumReader          reader.Reader
}

func defaultGeometry(ctx context.Context, r reader.Reader, id int64) (orb.Geometry, []map[string]int64, error) {

	if r == nil {
		return nil, nil, fmt.Errorf("Missing default geometry reader")
	}

	body, err := wof_reader.LoadBytes(ctx, r, id)

	if err != nil {
		return nil, nil, fmt.Errorf("Failed to load default feature %d, %w", id, err)
	}

	pt, _, err := properties.Centroid(body)

	if err != nil {
		return nil, nil, fmt.Errorf("Failed to derive default centroid, %w", err)
	}

	return *pt, properties.Hierarchies(body), nil
}

func altPath(id int64, label string) (string, error) {

	return uri.Id2RelPath(id, &uri.URIArgs{
		IsAlternate: true,
		AltGeom:     &uri.AltGeom{Source: label},
	})
}

func loadAlternates(ctx context.Context, r reader.Reader, id int64, labels []string) ([]*alt.WhosOnFirstAltFeature, error) {

	return parallel.Map(ctx, labels, func(label string) (*alt.WhosOnFirstAltFeature, error) {

		path, err := altPath(id, label)

		if err != nil {
			return nil, fmt.Errorf("Failed to derive path for %s, %w", label, err)
		}

		fh, err := r.Read(ctx, path)

		if err != nil {
			return nil, fmt.Errorf("Failed to read %s, %w", path, err)
		}

		defer fh.Close()

		var f alt.WhosOnFirstAltFeature
		err = json.UnmarshalRead(fh, &f)

		if err != nil {
			return nil, fmt.Errorf("Failed to decode %s, %w", path, err)
		}

		if f.Geometry == nil || f.Geometry.Geometry() == nil || f.Properties["src:alt_label"] != label {
			return nil, fmt.Errorf("Invalid alternate geometry in %s", path)
		}

		return &f, nil
	})
}

// AssignReferences updates a depiction's alternate geometries, principal record
// and parent subject. An empty reference list removes all georeferences.
func AssignReferences(ctx context.Context, opts *AssignReferencesOptions, depiction_id int64, refs ...*Reference) ([]byte, error) {

	labels := make(map[string]bool)
	alt_labels := make([]string, 0)
	place_ids := make([]int64, 0)
	depicted := make([]map[string]any, 0)

	for _, ref := range refs {

		if ref == nil || ref.Label == "" || len(ref.Ids) == 0 {
			return nil, fmt.Errorf("Missing reference label or IDs")
		}

		label := DeriveAltLabelFromReference(ref)

		if labels[ref.Label] || slices.Contains(alt_labels, label) {
			return nil, fmt.Errorf("Duplicate reference or alternate label %q (%s)", ref.Label, label)
		}

		labels[ref.Label] = true
		alt_labels = append(alt_labels, label)
		place_ids = append(place_ids, ref.Ids...)
		depicted = append(depicted, ref.depicted())
	}

	depiction_body, err := wof_reader.LoadBytes(ctx, opts.DepictionReader, depiction_id)

	if err != nil {
		return nil, fmt.Errorf("Failed to read depiction %d, %w", depiction_id, err)
	}

	repo, err := properties.Repo(depiction_body)

	if err != nil {
		return nil, fmt.Errorf("Failed to derive depiction repository, %w", err)
	}

	subject_id, err := properties.ParentId(depiction_body)

	if err != nil {
		return nil, fmt.Errorf("Failed to derive subject ID, %w", err)
	}

	existing, err := properties.AltGeometries(depiction_body)

	if err != nil {
		return nil, fmt.Errorf("Failed to determine alternate geometries, %w", err)
	}

	// Retained alternates must keep their place associations in both principal records.
	if len(refs) > 0 {
		for _, previous := range depictionReferences(depiction_body) {

			if labels[previous.Label] {
				continue
			}

			alt_label := DeriveAltLabelFromReference(&previous)

			if slices.Contains(existing, alt_label) && slices.Contains(alt_labels, alt_label) {
				return nil, fmt.Errorf("Alternate label %q already belongs to %q", alt_label, previous.Label)
			}

			depicted = append(depicted, previous.depicted())
			place_ids = append(place_ids, previous.Ids...)
		}
	}

	to_fetch := make([]string, 0)

	for _, label := range existing {
		if slices.Contains(alt_labels, label) || len(refs) == 0 && strings.HasPrefix(label, GEOREF_ALT_PREFIX) {
			continue
		}
		to_fetch = append(to_fetch, label)
		alt_labels = append(alt_labels, label)
	}

	others, err := loadAlternates(ctx, opts.DepictionReader, depiction_id, to_fetch)

	if err != nil {
		return nil, err
	}

	places, err := loadPlaces(ctx, opts.WhosOnFirstReader, place_ids)

	if err != nil {
		return nil, err
	}

	belongsto, hiers, err := aggregatePlaces(place_ids, places)

	if err != nil {
		return nil, err
	}

	src_geom := "sfomuseum#georeference"

	if opts.SourceGeomSuffix != "" {
		src_geom += "-" + opts.SourceGeomSuffix
	}

	features := make([]*alt.WhosOnFirstAltFeature, 0)
	offset := 0

	for i, ref := range refs {

		points := make(orb.MultiPoint, 0, len(ref.Ids))

		for range ref.Ids {
			pt, _, err := properties.Centroid(places[offset])

			if err != nil {
				return nil, fmt.Errorf("Failed to derive centroid for %d, %w", place_ids[offset], err)
			}

			points = append(points, *pt)
			offset++
		}

		features = append(features, &alt.WhosOnFirstAltFeature{
			Type:     "Feature",
			Id:       depiction_id,
			Geometry: geojson.NewGeometry(points),
			Properties: map[string]any{
				"wof:id":        depiction_id,
				"wof:repo":      repo,
				"src:alt_label": alt_labels[i],
				"src:geom":      src_geom,
				ref.Label:       ref.Ids,
			},
		})
	}

	features = append(features, others...)

	// The camera, not the centroid of its field of view, belongs in the principal geometry.
	for i, label := range alt_labels {
		if label == "geotag-fov" {
			lon := gjson.GetBytes(depiction_body, "properties.geotag:camera_longitude")
			lat := gjson.GetBytes(depiction_body, "properties.geotag:camera_latitude")
			if lon.Exists() && lat.Exists() {
				features[i].Geometry = geojson.NewGeometry(orb.Point{lon.Float(), lat.Float()})
			}
		}
	}

	var depiction_geom orb.Geometry

	if len(features) == 0 {
		depiction_geom, hiers, err = defaultGeometry(ctx, opts.SFOMuseumReader, opts.DefaultGeometryFeatureId)
	} else {
		depiction_geom, err = alt.DeriveMultiPointGeometry(ctx, features...)
	}

	if err != nil {
		return nil, fmt.Errorf("Failed to derive depiction geometry, %w", err)
	}

	updates := map[string]any{
		"properties.src:geom":                               src_geom,
		"properties.src:geom_alt":                           alt_labels,
		"properties.wof:hierarchy":                          hiers,
		"properties." + geo.RESERVED_GEOREFERENCE_BELONGSTO: belongsto,
		"properties." + geo.RESERVED_GEOREFERENCE_DEPICTED:  depicted,
		"geometry": geojson.NewGeometry(depiction_geom),
	}

	depiction_changed, depiction_body, err := export.AssignPropertiesIfChanged(ctx, depiction_body, updates)

	if err != nil {
		return nil, fmt.Errorf("Failed to update depiction, %w", err)
	}

	if depiction_changed {
		depiction_body, err = export.AssignProperties(ctx, depiction_body, map[string]any{
			"properties." + geo.RESERVED_GEOREFERENCE_LASTMODIFIED: time.Now().Unix(),
		})

		if err != nil {
			return nil, fmt.Errorf("Failed to assign depiction timestamp, %w", err)
		}
	}

	subject_body, err := wof_reader.LoadBytes(ctx, opts.SubjectReader, subject_id)

	if err != nil {
		return nil, fmt.Errorf("Failed to load subject %d, %w", subject_id, err)
	}

	recompile_opts := &RecompileGeorefencesForSubjectOptions{
		DepictionReader:          opts.DepictionReader,
		SFOMuseumReader:          opts.SFOMuseumReader,
		WhosOnFirstReader:        opts.WhosOnFirstReader,
		DefaultGeometryFeatureId: opts.DefaultGeometryFeatureId,
		SkipList: map[int64]*SkipListItem{
			depiction_id: {Geometry: depiction_geom, Depicted: depicted},
		},
	}

	subject_changed, subject_body, err := RecompileGeorefencesForSubject(ctx, recompile_opts, subject_body)

	if err != nil {
		return nil, fmt.Errorf("Failed to recompile subject, %w", err)
	}

	writers, err := geo_writers.CreateWriters(ctx, &geo_writers.CreateWritersOptions{
		SubjectWriterURI:   opts.SubjectWriterURI,
		DepictionWriterURI: opts.DepictionWriterURI,
		GithubWriterOptions: &github.UpdateWriterURIOptions{
			Author:        opts.Author,
			WhosOnFirstId: depiction_id,
			Action:        github.GeoreferenceAction,
		},
	})

	if err != nil {
		return nil, fmt.Errorf("Failed to create georeference writers, %w", err)
	}

	for i := range refs {
		path, err := altPath(depiction_id, alt_labels[i])

		if err != nil {
			return nil, fmt.Errorf("Failed to derive alternate path, %w", err)
		}

		body, err := alt.FormatAltFeature(features[i])

		if err != nil {
			return nil, fmt.Errorf("Failed to format %s, %w", path, err)
		}

		_, err = writers.DepictionWriter.Write(ctx, path, bytes.NewReader(body))

		if err != nil {
			return nil, fmt.Errorf("Failed to write %s, %w", path, err)
		}
	}

	if depiction_changed {
		_, err = wof_writer.WriteBytes(ctx, writers.DepictionMultiWriter, depiction_body)

		if err != nil {
			return nil, fmt.Errorf("Failed to write depiction, %w", err)
		}
	}

	if subject_changed {
		_, err = wof_writer.WriteBytes(ctx, writers.SubjectMultiWriter, subject_body)

		if err != nil {
			return nil, fmt.Errorf("Failed to write subject, %w", err)
		}
	}

	err = writers.Close(ctx)

	if err != nil {
		return nil, err
	}

	fc, err := writers.AsFeatureCollectionWithDefaults(subject_body, depiction_body)

	if err != nil {
		return nil, err
	}

	return fc.MarshalJSON()
}
