package georeference

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-reader/v2"
)

type fixtureReader struct {
	reader.Reader
	files map[string]string
}

type fixtureFile struct {
	*strings.Reader
}

func (f *fixtureFile) Close() error {
	return nil
}

func (r *fixtureReader) Read(ctx context.Context, path string) (io.ReadSeekCloser, error) {

	body, ok := r.files[path]

	if !ok {
		return nil, fmt.Errorf("Unexpected read of %s", path)
	}

	return &fixtureFile{strings.NewReader(body)}, nil
}

func TestReferenceCollisions(t *testing.T) {

	for _, other := range []*Reference{
		{Label: "test_from", Ids: []int64{2}},
		{Label: "other", AltLabel: "georef_test_from", Ids: []int64{2}},
	} {
		_, err := AssignReferences(t.Context(), &AssignReferencesOptions{}, 10, &Reference{Label: "Test:From", Ids: []int64{1}}, other)

		if err == nil || !strings.Contains(err.Error(), "georef_test_from") {
			t.Fatalf("Expected alternate collision, got %v", err)
		}
	}
}

func TestAssignReferences(t *testing.T) {

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	images := &fixtureReader{files: map[string]string{
		"100/100.geojson": `{"type":"Feature","properties":{
			"wof:id":100,"wof:repo":"test","wof:name":"Fixture","wof:placetype":"custom","wof:parent_id":500,
			"src:geom":"test","src:geom_alt":["georef_via","second"],"georef:depicted":[{"georef:label":"via","wof:depicts":[302]}]
		},"geometry":{"type":"Point","coordinates":[99,89]}}`,
		"101/101.geojson":                `{"type":"Feature","properties":{"wof:id":101,"georef:depicted":[{"georef:label":"to","wof:depicts":[301]}]},"geometry":{"type":"Point","coordinates":[7,8]}}`,
		"100/100-alt-georef_via.geojson": `{"type":"Feature","properties":{"src:alt_label":"georef_via"},"geometry":{"type":"Point","coordinates":[3,4]}}`,
		"100/100-alt-second.geojson":     `{"type":"Feature","properties":{"src:alt_label":"second"},"geometry":{"type":"Point","coordinates":[5,6]}}`,
	}}
	subjects := &fixtureReader{files: map[string]string{
		"500/500.geojson": `{"type":"Feature","properties":{"wof:id":500,"wof:repo":"test","wof:name":"Fixture","wof:placetype":"custom","src:geom":"test","millsfield:images":[100,101]},"geometry":{"type":"Point","coordinates":[0,0]}}`,
	}}
	places := &fixtureReader{files: map[string]string{
		"300/300.geojson": `{"properties":{"lbl:longitude":1,"lbl:latitude":2,"wof:hierarchy":[{"region_id":20}]}}`,
		"301/301.geojson": `{"properties":{"wof:hierarchy":[{"region_id":20,"country_id":10}]}}`,
		"302/302.geojson": `{"properties":{"wof:hierarchy":[{"country_id":10}]}}`,
	}}
	opts := &AssignReferencesOptions{
		DepictionReader: images, SubjectReader: subjects, WhosOnFirstReader: places,
		SubjectWriterURI: "null://", DepictionWriterURI: "null://",
	}

	body, err := AssignReferences(ctx, opts, 100, &Reference{Label: "from", Ids: []int64{300}})

	if err != nil {
		t.Fatal(err)
	}

	subject := gjson.GetBytes(body, "features.0")

	if subject.Get("geometry.coordinates").Raw != "[[1,2],[3,4],[5,6],[7,8]]" {
		t.Fatalf("Lost alternate or sibling coordinates: %s", subject)
	}

	if subject.Get("properties.georef:depicted.via").Raw != "[302]" {
		t.Fatalf("Lost retained place association: %s", subject)
	}

	if subject.Get("properties.georef:whosonfirst_belongsto").Raw != "[10,20,300,301,302]" {
		t.Fatalf("Wrong ancestor roll-up: %s", subject)
	}
}

func TestRemoveLastReference(t *testing.T) {

	r := &fixtureReader{files: map[string]string{
		"100/100.geojson": `{"type":"Feature","properties":{"wof:id":100,"wof:repo":"test","wof:name":"Fixture","wof:placetype":"custom","src:geom":"test","wof:parent_id":500,"src:geom_alt":["georef_from"],"georef:depicted":[{"georef:label":"from","wof:depicts":[300]}]},"geometry":{"type":"Point","coordinates":[1,2]}}`,
		"500/500.geojson": `{"type":"Feature","properties":{"wof:id":500,"wof:repo":"test","wof:name":"Fixture","wof:placetype":"custom","src:geom":"test","millsfield:images":[100],"georef:depictions":[100]},"geometry":{"type":"Point","coordinates":[1,2]}}`,
		"600/600.geojson": `{"properties":{"lbl:longitude":5,"lbl:latitude":6,"wof:hierarchy":[{"campus_id":600},{"country_id":10}]}}`,
	}}
	opts := &AssignReferencesOptions{
		DepictionReader: r, SubjectReader: r, SFOMuseumReader: r, DefaultGeometryFeatureId: 600,
		SubjectWriterURI: "null://", DepictionWriterURI: "null://",
	}

	body, err := RemoveAllReferences(t.Context(), opts, 100)

	if err != nil {
		t.Fatal(err)
	}

	for _, feature := range gjson.GetBytes(body, "features").Array() {
		if feature.Get("geometry.coordinates").Raw != "[5,6]" || feature.Get("properties.wof:hierarchy.#").Int() != 2 {
			t.Fatalf("Lost default coordinates or hierarchy: %s", feature)
		}
	}

	if gjson.GetBytes(body, "features.0.properties.georef:depictions").Raw != "[]" {
		t.Fatalf("Removed depiction still indexed: %s", body)
	}
}
