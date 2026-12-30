package geotag

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	geojson "github.com/sfomuseum/go-geojson-geotag/v2"
	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-reader/v2"
)

func TestUpdateDepiction(t *testing.T) {

	depiction_id := int64(1527827539) // negative: San Francisco International Airport (SFO), Pancake Palace restaurant
	// parent_id := int64(1159396131)    // Central Terminal (1954~ to 1963~)

	ctx := context.Background()

	path_fixtures, err := filepath.Abs("../fixtures")

	if err != nil {
		t.Fatalf("Failed to derive absolute path, %v", err)
	}

	geotag_name := fmt.Sprintf("geotag/%d.geojson", depiction_id)
	geotag_path := filepath.Join(path_fixtures, geotag_name)

	geotag_fh, err := os.Open(geotag_path)

	if err != nil {
		t.Fatalf("Failed to open %s, %v", geotag_path, err)
	}

	defer geotag_fh.Close()

	geotag_body, err := io.ReadAll(geotag_fh)

	if err != nil {
		t.Fatalf("Failed to read %s, %v", geotag_path, err)
	}

	f, err := geojson.NewGeotagFeature(geotag_body)

	if err != nil {
		t.Fatalf("Failed to create geotag feature from %s, %v", geotag_path, err)
	}

	update := &Depiction{
		DepictionId: depiction_id,
		Feature:     f,
	}

	img_reader_uri := fmt.Sprintf("repo://%s/sfomuseum-data-media-collection", path_fixtures)
	img_writer_uri := "null://"

	obj_reader_uri := fmt.Sprintf("repo://%s/sfomuseum-data-collection", path_fixtures)
	obj_writer_uri := "null://"

	arch_reader_uri := fmt.Sprintf("repo://%s/sfomuseum-data-architecture", path_fixtures)

	img_reader, err := reader.NewReader(ctx, img_reader_uri)

	if err != nil {
		t.Fatalf("Failed to create depiction reader, %v", err)
	}

	obj_reader, err := reader.NewReader(ctx, obj_reader_uri)

	if err != nil {
		t.Fatalf("Failed to create subject reader, %v", err)
	}

	arch_reader, err := reader.NewReader(ctx, arch_reader_uri)

	if err != nil {
		t.Fatalf("Failed to create architecture reader, %v", err)
	}

	opts := &AddGeotagDepictionOptions{
		DepictionReader:    img_reader,
		SubjectReader:      obj_reader,
		WhosOnFirstReader:  arch_reader,
		DepictionWriterURI: img_writer_uri,
		SubjectWriterURI:   obj_writer_uri,
	}

	body, err := AddGeotagDepiction(ctx, opts, update)

	if err != nil {
		t.Fatalf("Failed to update depiction, %v", err)
	}

	features_rsp := gjson.GetBytes(body, "features")

	count_features := len(features_rsp.Array())

	if count_features != 3 {
		t.Fatalf("Expected to find 3 features,, but got %d", count_features)
	}

	for idx, f_rsp := range features_rsp.Array() {

		switch idx {
		case 0: // subject

			depicts_rsp := f_rsp.Get("properties.geotag:depictions")

			if !depicts_rsp.Exists() {
				t.Fatalf("Failed to find geotag:depictions property in feature at offset %d", idx)
			}

		case 1: // depiction

			subject_rsp := f_rsp.Get("properties.geotag:subject")

			if !subject_rsp.Exists() {
				t.Fatalf("Failed to find geotag:subject property in feature at offset %d", idx)
			}

			wof_rsp := f_rsp.Get("properties.geotag:whosonfirst_target")

			if !wof_rsp.Exists() {
				t.Fatalf("Failed to find geotag:whosonfirst_target property in feature at offset %d", idx)
			}

		case 2: // alt file
		}
	}

	var tmp map[string]any
	err = json.Unmarshal(body, &tmp)

	if err != nil {
		t.Fatalf("Failed to unmarshal update, %v", err)
	}

	err = json.MarshalWrite(os.Stdout, tmp, jsontext.WithIndent(" "))

	if err != nil {
		t.Fatalf("Failed to encode update, %v", err)
	}
}

type memReader struct {
	reader.Reader
	records map[string][]byte
}

func (r *memReader) Read(ctx context.Context, uri string) (io.ReadSeekCloser, error) {

	body, ok := r.records[uri]

	if !ok {
		return nil, errors.New("not found")
	}

	return &nopReadSeekCloser{Reader: bytes.NewReader(body)}, nil
}

type nopReadSeekCloser struct {
	*bytes.Reader
}

func (n *nopReadSeekCloser) Close() error {
	return nil
}

func TestAddGeotagDepictionPreservesCameraAndTarget(t *testing.T) {

	ctx := context.Background()

	geotag_body := []byte(`{
		"type": "Feature",
		"properties": {
			"geotag:angle": 60,
			"geotag:bearing": -15,
			"geotag:distance": 78,
			"geotag:camera": {
				"wof:parent_id": 200,
				"wof:hierarchy": [{"campus_id": 10, "terminal_id": 200}]
			},
			"geotag:target": {
				"wof:parent_id": 300,
				"wof:hierarchy": [{"campus_id": 10, "terminal_id": 300}]
			}
		},
		"geometry": {
			"type": "GeometryCollection",
			"geometries": [
				{
					"type": "Point",
					"coordinates": [-122.390, 37.615]
				},
				{
					"type": "LineString",
					"coordinates": [
						[-122.391, 37.616],
						[-122.389, 37.616]
					]
				}
			]
		}
	}`)

	f, err := geojson.NewGeotagFeature(geotag_body)

	if err != nil {
		t.Fatalf("Failed to create geotag feature, %v", err)
	}

	update := &Depiction{
		DepictionId: 1001,
		Feature:     f,
	}

	depiction_r := &memReader{
		records: map[string][]byte{
			"100/1/1001.geojson": []byte(`{
				"type": "Feature",
				"properties": {
					"wof:id": 1001,
					"wof:parent_id": 500,
					"wof:name": "Depiction 1",
					"georef:depicted": [{"georef:label":"from","wof:depicts":[400,401]}],
					"wof:placetype": "custom",
					"wof:repo": "sfomuseum-data-test",
					"wof:country": "US",
					"wof:hierarchy": [{"campus_id": 10}]
				},
				"geometry": {"type": "Point", "coordinates": [-122.390, 37.615]}
			}`),
			"100/2/1002.geojson": []byte(`{
				"type": "Feature",
				"properties": {
					"wof:id": 1002,
					"wof:parent_id": 500,
					"wof:name": "Depiction 2",
					"wof:placetype": "custom",
					"wof:repo": "sfomuseum-data-test",
					"wof:country": "US",
					"wof:hierarchy": [{"campus_id": 10}],
					"geotag:camera_latitude": 37.617,
					"geotag:camera_longitude": -122.391,
					"geotag:whosonfirst_camera": 201,
					"geotag:whosonfirst_target": 301
				},
				"geometry": {"type": "Point", "coordinates": [-122.391, 37.617]}
			}`),
		},
	}

	subject_r := &memReader{
		records: map[string][]byte{
			"500/500.geojson": []byte(`{
				"type": "Feature",
				"properties": {
					"wof:id": 500,
					"wof:parent_id": 10,
					"wof:name": "Subject",
					"georef:depictions": [1001],
					"georef:depicted": {"from":[400,401]},
					"wof:placetype": "custom",
					"wof:repo": "sfomuseum-data-test",
					"wof:country": "US",
					"wof:hierarchy": [{"campus_id": 10}],
					"geotag:depictions": [1002]
				},
				"geometry": {"type": "Point", "coordinates": [-122.390, 37.615]}
			}`),
		},
	}

	wof_r := &memReader{
		records: map[string][]byte{
			"400/400.geojson": []byte(`{"geometry":{"type":"Point","coordinates":[1,2]}}`),
			"401/401.geojson": []byte(`{"geometry":{"type":"MultiPoint","coordinates":[[3,4],[1,2]]}}`),
			"200/200.geojson": []byte(`{
				"type": "Feature",
				"properties": {
					"wof:id": 200,
					"wof:name": "Camera Parent",
					"wof:country": "US",
					"iso:country": "US",
					"wof:hierarchy": [{"campus_id": 10, "terminal_id": 200}]
				},
				"geometry": {"type": "Point", "coordinates": [-122.390, 37.615]}
			}`),
			"300/300.geojson": []byte(`{
				"type": "Feature",
				"properties": {
					"wof:id": 300,
					"wof:name": "Target Parent",
					"wof:country": "US",
					"iso:country": "US",
					"wof:hierarchy": [{"campus_id": 10, "terminal_id": 300}]
				},
				"geometry": {"type": "Point", "coordinates": [-122.389, 37.616]}
			}`),
		},
	}

	opts := &AddGeotagDepictionOptions{
		DepictionReader:    depiction_r,
		SubjectReader:      subject_r,
		WhosOnFirstReader:  wof_r,
		DepictionWriterURI: "null://",
		SubjectWriterURI:   "null://",
	}

	body, err := AddGeotagDepiction(ctx, opts, update)

	if err != nil {
		t.Fatalf("Failed to add geotag depiction, %v", err)
	}

	subject_rsp := gjson.GetBytes(body, "features.0")

	if subject_rsp.Get("geometry.coordinates").Raw != "[[1,2],[3,4],[-122.39,37.615],[-122.391,37.617]]" {
		t.Fatalf("Incorrect subject geometry: %s", subject_rsp)
	}

	if gjson.GetBytes(body, "features.1.geometry.coordinates").Raw != "[[1,2],[3,4],[-122.39,37.615]]" {
		t.Fatalf("Incorrect depiction geometry: %s", body)
	}

	cameras := make([]int64, 0)

	for _, r := range subject_rsp.Get("properties.geotag:whosonfirst_camera").Array() {
		cameras = append(cameras, r.Int())
	}

	targets := make([]int64, 0)

	for _, r := range subject_rsp.Get("properties.geotag:whosonfirst_target").Array() {
		targets = append(targets, r.Int())
	}

	if !slices.Contains(cameras, 200) || !slices.Contains(cameras, 201) {
		t.Fatalf("Expected camera IDs [200 201], got %v", cameras)
	}

	if slices.Contains(cameras, 301) {
		t.Fatalf("Unexpected target ID 301 in camera IDs: %v", cameras)
	}

	if !slices.Contains(targets, 300) || !slices.Contains(targets, 301) {
		t.Fatalf("Expected target IDs [300 301], got %v", targets)
	}

	subject_r.records["500/500.geojson"] = []byte(subject_rsp.Raw)
	depiction_r.records["100/1/1001.geojson"] = []byte(gjson.GetBytes(body, "features.1").Raw)
	depiction_r.records["100/1/1001-alt-geotag-fov.geojson"] = []byte(gjson.GetBytes(body, "features.2").Raw)

	removed, err := RemoveGeotagDepiction(ctx, &RemoveGeotagDepictionOptions{
		DepictionReader:    depiction_r,
		SubjectReader:      subject_r,
		WhosOnFirstReader:  wof_r,
		DepictionWriterURI: "null://",
		SubjectWriterURI:   "null://",
	}, update)

	if err != nil {
		t.Fatal(err)
	}

	if gjson.GetBytes(removed, "features.0.geometry.coordinates").Raw != "[[1,2],[3,4],[-122.391,37.617]]" ||
		gjson.GetBytes(removed, "features.1.geometry.coordinates").Raw != "[[1,2],[3,4]]" {
		t.Fatalf("Removing the camera changed other coordinates: %s", removed)
	}
}
