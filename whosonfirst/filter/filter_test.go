package filter

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/whosonfirst/go-reader/v2"
)

type testReader struct {
	reader.Reader
	err error
}

type testFile struct {
	*strings.Reader
}

func (f *testFile) Close() error {
	return nil
}

func (r *testReader) Read(ctx context.Context, path string) (io.ReadSeekCloser, error) {
	if r.err != nil {
		return nil, r.err
	}
	return &testFile{strings.NewReader(`{"properties":{"wof:lastmodified":1}}`)}, nil
}

func TestFilterCancellationAndErrors(t *testing.T) {

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := FilterByLastModified(ctx, &testReader{}, &testReader{}, 1, 2)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Expected cancellation, got %v", err)
	}

	failed := errors.New("source unavailable")
	_, err = FilterByLastModified(t.Context(), &testReader{err: failed}, &testReader{}, 1, 2)

	if !errors.Is(err, failed) || !strings.Contains(err.Error(), "load 1") || !strings.Contains(err.Error(), "load 2") {
		t.Fatalf("Missing worker errors: %v", err)
	}
}
