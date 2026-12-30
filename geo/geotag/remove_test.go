package geotag

import (
	"testing"

	"github.com/tidwall/gjson"
)

func TestRemoveGeotagPreservesSiblingAndPlaces(t *testing.T) {

	images := &memReader{records: map[string][]byte{
		"100/100.geojson": []byte(`{
			"type":"Feature","properties":{
				"wof:id":100,"wof:parent_id":500,"wof:repo":"test","wof:name":"Image","wof:placetype":"custom","src:geom":"test",
				"geotag:subject":500,"geotag:camera_longitude":1,"geotag:camera_latitude":2,"src:geom_alt":["georef_from"],
				"georef:depicted":[{"georef:label":"from","wof:depicts":[300]}]
			},"geometry":{"type":"Point","coordinates":[1,2]}}`),
		"101/101.geojson": []byte(`{"properties":{
			"geotag:camera_longitude":3,"geotag:camera_latitude":4,
			"geotag:whosonfirst_camera":201,"geotag:whosonfirst_target":202,"geotag:whosonfirst_belongsto":[10,201,202]}}`),
	}}
	subjects := &memReader{records: map[string][]byte{
		"500/500.geojson": []byte(`{
			"type":"Feature","properties":{
				"wof:id":500,"wof:parent_id":10,"wof:repo":"test","wof:name":"Subject","wof:placetype":"custom","src:geom":"test",
				"geotag:depictions":[100,101],"geotag:whosonfirst_camera":[200,201],
				"georef:depictions":[100],"georef:depicted":{"from":[300]}
			},"geometry":{"type":"Point","coordinates":[1,2]}}`),
	}}
	places := &memReader{records: map[string][]byte{
		"300/300.geojson": []byte(`{"geometry":{"type":"Point","coordinates":[5,6]}}`),
	}}
	opts := &RemoveGeotagDepictionOptions{
		DepictionReader: images, SubjectReader: subjects, WhosOnFirstReader: places,
		DepictionWriterURI: "null://", SubjectWriterURI: "null://",
	}

	body, err := RemoveGeotagDepiction(t.Context(), opts, &Depiction{DepictionId: 100})

	if err != nil {
		t.Fatal(err)
	}

	expected := map[string]string{
		"features.0.geometry.coordinates":                    "[[5,6],[3,4]]",
		"features.0.properties.geotag:depictions":            "[101]",
		"features.0.properties.geotag:whosonfirst_camera":    "[201]",
		"features.0.properties.geotag:whosonfirst_target":    "[202]",
		"features.0.properties.geotag:whosonfirst_belongsto": "[10,201,202]",
		"features.1.geometry.coordinates":                    "[5,6]",
		"features.1.properties.geotag:camera_latitude":       "",
	}

	for path, want := range expected {
		got := gjson.GetBytes(body, path).Raw

		if got != want {
			t.Errorf("Expected %s to be %q, got %q", path, want, got)
		}
	}
}
