package icao

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
)

func TestICAOLookupCancelReturnsError(t *testing.T) {

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	body := `[{"designator":"B738","manufacturer_code":"BOEING"}]`
	r := io.NopCloser(strings.NewReader(body))

	lookup_func := NewICAOLookupFuncWithReader(ctx, r)
	_, err := NewICAOLookupWithLookupFunc(ctx, lookup_func)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Expected context.Canceled, got %v", err)
	}
}

func TestICAOLookupConcurrentAppendAndFind(t *testing.T) {

	ctx := context.Background()

	lu := &ICAOLookup{}

	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			a := &Aircraft{
				Designator:       "A320",
				ManufacturerCode: "AIRBUS",
			}

			err := lu.Append(ctx, a)

			if err != nil {
				t.Errorf("Append failed: %v", err)
			}

			_, _ = lu.Find(ctx, "A320")
		}()
	}

	wg.Wait()

	results, err := lu.Find(ctx, "A320")

	if err != nil {
		t.Fatalf("Find failed: %v", err)
	}

	if len(results) != 20 {
		t.Fatalf("Expected 20 results after concurrent appends, got %d", len(results))
	}
}
