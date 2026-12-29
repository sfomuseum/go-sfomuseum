package writers

import (
	"context"
	"strings"
	"testing"
)

func TestCreateWritersAsFeatureCollectionAndClose(t *testing.T) {

	ctx := context.Background()

	opts := &CreateWritersOptions{
		DepictionWriterURI: "null://",
		SubjectWriterURI:   "null://",
	}

	w, err := CreateWriters(ctx, opts)

	if err != nil {
		t.Fatalf("Failed to create writers, %v", err)
	}

	subject_body := `{"type":"Feature","properties":{"wof:id":1},"geometry":{"type":"Point","coordinates":[-122.39,37.61]}}`
	depiction_body := `{"type":"Feature","properties":{"wof:id":2},"geometry":{"type":"Point","coordinates":[-122.39,37.61]}}`

	_, err = w.SubjectMultiWriter.Write(ctx, "1/1.geojson", strings.NewReader(subject_body))

	if err != nil {
		t.Fatalf("Failed to write subject, %v", err)
	}

	_, err = w.DepictionMultiWriter.Write(ctx, "2/2.geojson", strings.NewReader(depiction_body))

	if err != nil {
		t.Fatalf("Failed to write depiction, %v", err)
	}

	fc, err := w.AsFeatureCollection()

	if err != nil {
		t.Fatalf("Failed to build FeatureCollection, %v", err)
	}

	if len(fc.Features) != 2 {
		t.Fatalf("Expected 2 features, got %d", len(fc.Features))
	}

	err = w.Close(ctx)

	if err != nil {
		t.Fatalf("Failed to close writers, %v", err)
	}
}
