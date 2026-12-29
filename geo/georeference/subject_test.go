package georeference

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/whosonfirst/go-reader/v2"
)

type failingDepictionReader struct {
	reader.Reader
}

func (r *failingDepictionReader) Read(ctx context.Context, uri string) (io.ReadSeekCloser, error) {
	return nil, errors.New("read failed")
}

func TestRecompileGeorefencesForSubjectErrorReturnsPromptly(t *testing.T) {

	ctx := context.Background()

	subject_body := []byte(`{
		"type": "Feature",
		"properties": {
			"wof:id": 500,
			"millsfield:images": [1001, 1002, 1003, 1004]
		},
		"geometry": {
			"type": "Point",
			"coordinates": [-122.390, 37.615]
		}
	}`)

	opts := &RecompileGeorefencesForSubjectOptions{
		DepictionReader: &failingDepictionReader{},
	}

	done := make(chan error, 1)

	go func() {
		_, _, err := RecompileGeorefencesForSubject(ctx, opts, subject_body)
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Expected error from failing depiction reader, got nil")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("RecompileGeorefencesForSubject blocked on worker error")
	}
}
