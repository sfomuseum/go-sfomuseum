package geometry

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/paulmach/orb"
	"github.com/whosonfirst/go-reader/v2"
)

type failingReader struct {
	reader.Reader
}

func (r *failingReader) Read(ctx context.Context, uri string) (io.ReadSeekCloser, error) {
	return nil, errors.New("read failed")
}

func TestAddPointIfNotExist(t *testing.T) {

	test_points := []orb.Point{
		orb.Point{-64.764346, 32.296698},
		orb.Point{-118.25703, 34.05513},
		orb.Point{-118.25703, 34.05513},
	}

	points := make([]orb.Point, 0)

	for _, pt := range test_points {
		points = AddPointIfNotExist(points, pt)
	}

	if len(points) != 2 {
		t.Fatalf("Expected 2 points, but got %d", len(points))
	}

}

func TestDeriveMultiPointFromIdsErrorReturnsPromptly(t *testing.T) {

	ctx := context.Background()
	r := &failingReader{}

	done := make(chan error, 1)

	go func() {
		_, err := DeriveMultiPointFromIds(ctx, r, 1, 2, 3, 4, 5)
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Expected error from failing reader, got nil")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("DeriveMultiPointFromIds blocked on worker error")
	}
}
