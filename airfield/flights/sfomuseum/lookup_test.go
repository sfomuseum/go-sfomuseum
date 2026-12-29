package sfomuseum

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestFlightsLookupCancelReturnsError(t *testing.T) {

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	lookup_init = sync.Once{}
	lookup_init_err = nil
	lookup_table = nil

	list := []*Flight{
		{WhosOnFirstId: 123, SFOMuseumFlightId: "UA100"},
	}

	lookup_func := NewSFOMuseumLookupFuncWithFlights(ctx, list)
	_, err := NewSFOMuseumLookupWithLookupFunc(ctx, lookup_func)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Expected context.Canceled, got %v", err)
	}
}

func TestFlightsLookupConcurrentAppendAndFind(t *testing.T) {

	ctx := context.Background()

	lookup_init = sync.Once{}
	lookup_init_err = nil
	lookup_table = new(sync.Map)

	lu := &FlightsLookup{}

	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)

		go func(n int64) {
			defer wg.Done()

			fl := &Flight{
				WhosOnFirstId:     1000 + n,
				SFOMuseumFlightId: "UA100",
			}

			err := lu.Append(ctx, fl)

			if err != nil {
				t.Errorf("Append failed: %v", err)
			}

			_, _ = lu.Find(ctx, "UA100")
		}(int64(i))
	}

	wg.Wait()

	results, err := lu.Find(ctx, "UA100")

	if err != nil {
		t.Fatalf("Find failed: %v", err)
	}

	if len(results) != 20 {
		t.Fatalf("Expected 20 results after concurrent appends, got %d", len(results))
	}
}
