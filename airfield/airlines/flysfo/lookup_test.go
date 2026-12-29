package flysfo

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/sfomuseum/go-sfomuseum/v2/airfield"
)

func TestSFOMuseumLookup(t *testing.T) {

	wofid_tests := map[string]int64{
		"VOI": 1360700749,
		"Y4":  1360700749,
	}

	ctx := context.Background()

	lu, err := airfield.NewLookup(ctx, "airlines://flysfo")

	if err != nil {
		t.Fatalf("Failed to create lookup, %v", err)
	}

	for code, wofid := range wofid_tests {

		results, err := lu.Find(ctx, code)

		if err != nil {
			t.Fatalf("Unable to find '%s', %v", code, err)
		}

		if len(results) != 1 {
			t.Fatalf("Invalid results for '%s'", code)
		}

		a := results[0].(*Airline)

		if a.WhosOnFirstId != wofid {
			t.Fatalf("Invalid match for '%s', expected %d but got %d", code, wofid, a.WhosOnFirstId)
		}
	}
}

func TestFlySFOLookupCancelReturnsError(t *testing.T) {

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	lookup_init = sync.Once{}
	lookup_init_err = nil
	lookup_table = nil

	list := []*Airline{
		{WhosOnFirstId: 1, IATACode: "TST", ICAOCode: "TSTA"},
	}

	lookup_func := NewFlySFOLookupFuncWithAirlines(ctx, list)
	_, err := NewFlySFOLookupWithLookupFunc(ctx, lookup_func)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Expected context.Canceled, got %v", err)
	}
}

func TestFlySFOLookupConcurrentAppendAndFind(t *testing.T) {

	ctx := context.Background()

	lookup_init = sync.Once{}
	lookup_init_err = nil
	lookup_table = new(sync.Map)

	lu := &FlySFOLookup{}

	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)

		go func(n int64) {
			defer wg.Done()

			a := &Airline{
				WhosOnFirstId: 5000 + n,
				IATACode:      "ZZ",
				ICAOCode:      "ZZZ",
			}

			err := lu.Append(ctx, a)

			if err != nil {
				t.Errorf("Append failed: %v", err)
			}

			_, _ = lu.Find(ctx, "ZZ")
		}(int64(i))
	}

	wg.Wait()

	results, err := lu.Find(ctx, "ZZ")

	if err != nil {
		t.Fatalf("Find failed: %v", err)
	}

	if len(results) != 20 {
		t.Fatalf("Expected 20 results after concurrent appends, got %d", len(results))
	}
}
