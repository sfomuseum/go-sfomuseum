package gates

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/sfomuseum/go-sfomuseum/v2/architecture"
)

func TestLookupIsolation(t *testing.T) {

	ctx := t.Context()
	canceled, cancel := context.WithCancel(ctx)
	cancel()

	load := NewLookupFuncWithGates(ctx, []*Gate{{Name: "A", WhosOnFirstId: 1}})
	_, err := NewLookupWithLookupFunc(canceled, load)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Expected cancellation, got %v", err)
	}

	first, err := NewLookupWithLookupFunc(ctx, load)

	if err != nil {
		t.Fatal(err)
	}

	_, err = first.Find(ctx, "pointer:1")

	if err == nil {
		t.Fatal("Found internal record key")
	}

	bad := NewLookupFuncWithReader(ctx, io.NopCloser(strings.NewReader("[")))
	_, err = NewLookupWithLookupFunc(ctx, bad)

	if err == nil {
		t.Fatal("Ignored malformed second source")
	}

	second, err := NewLookupWithLookupFunc(ctx, NewLookupFuncWithGates(ctx, []*Gate{{Name: "A", WhosOnFirstId: 2}}))

	if err != nil {
		t.Fatal(err)
	}

	for i, l := range []architecture.Lookup{first, second} {
		rows, err := l.Find(ctx, "A")

		if err != nil || len(rows) != 1 || rows[0].(*Gate).WhosOnFirstId != int64(i+1) {
			t.Fatalf("Wrong source %d: %v, %v", i, rows, err)
		}
	}
}

func TestEmbeddedAppendIsolation(t *testing.T) {

	ctx := t.Context()
	first, err := NewLookup(ctx, "gates://")

	if err != nil {
		t.Fatal(err)
	}

	err = first.Append(ctx, &Gate{Name: "pointer:1", WhosOnFirstId: 99})

	if err != nil {
		t.Fatal(err)
	}

	rows, err := first.Find(ctx, "pointer:1")

	if err != nil || len(rows) != 1 {
		t.Fatalf("Missing appended gate: %v, %v", rows, err)
	}

	second, err := NewLookup(ctx, "gates://")

	if err != nil {
		t.Fatal(err)
	}

	_, err = second.Find(ctx, "pointer:1")

	if err == nil {
		t.Fatal("Append leaked to second lookup")
	}
}

func TestGatesLookup(t *testing.T) {

	wofid_tests := map[string]int64{}

	ctx := context.Background()

	lu, err := architecture.NewLookup(ctx, "gates://")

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

		a := results[0].(*Gate)

		if a.WhosOnFirstId != wofid {
			t.Fatalf("Invalid match for '%s', expected %d but got %d", code, wofid, a.WhosOnFirstId)
		}
	}
}
