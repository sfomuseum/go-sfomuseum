package gates

import (
	"context"
	"log/slog"
	"testing"
)

type stubLookup struct {
	results []any
}

func (l *stubLookup) Find(ctx context.Context, code string) ([]any, error) {
	return l.results, nil
}

func (l *stubLookup) Append(ctx context.Context, data any) error {
	return nil
}

func TestFindAllGatesForDateDisambiguatesBoundary(t *testing.T) {

	ctx := context.Background()

	lu := &stubLookup{
		results: []any{
			&Gate{WhosOnFirstId: 1, Name: "A1", Inception: "2020-01-01", Cessation: "2024-06-17", IsCurrent: 0},
			&Gate{WhosOnFirstId: 2, Name: "A1", Inception: "2024-06-17", Cessation: "..", IsCurrent: 1},
		},
	}

	got, err := FindGateForDateWithLookup(ctx, lu, "A1", "2024-06-17")

	if err != nil {
		t.Fatalf("Expected disambiguated gate, got error: %v", err)
	}

	if got.WhosOnFirstId != 2 {
		t.Fatalf("Expected gate 2, got %d", got.WhosOnFirstId)
	}

	historical := &stubLookup{
		results: []any{
			&Gate{WhosOnFirstId: 10, Name: "A1", Inception: "2018-01-01", Cessation: "2021-11-09", IsCurrent: 0},
			&Gate{WhosOnFirstId: 20, Name: "A1", Inception: "2021-11-09", Cessation: "2024-06-17", IsCurrent: 0},
		},
	}

	got, err = FindGateForDateWithLookup(ctx, historical, "A1", "2021-11-09")

	if err != nil {
		t.Fatalf("Expected historical disambiguated gate, got error: %v", err)
	}

	if got.WhosOnFirstId != 20 {
		t.Fatalf("Expected gate 20, got %d", got.WhosOnFirstId)
	}
}

type gateTest struct {
	Id   int64
	Code string
	Date string
}

func TestFindCurrentGate(t *testing.T) {

	// slog.SetLogLoggerLevel(slog.LevelDebug)

	// "A9": 1763588417,

	tests := map[string]int64{
		"A9": 1947304077,
	}

	ctx := context.Background()

	for code, id := range tests {

		g, err := FindCurrentGate(ctx, code)

		if err != nil {
			t.Fatalf("Failed to find current gate for %s, %v", code, err)
		}

		if g.WhosOnFirstId != id {
			t.Fatalf("Unexpected ID for gate %s. Got %d but expected %d", code, g.WhosOnFirstId, id)
		}
	}
}

func TestFindGateForDate(t *testing.T) {

	slog.SetLogLoggerLevel(slog.LevelDebug)

	tests := []*gateTest{
		&gateTest{Id: 1763588201, Code: "B25", Date: "2021-11-09"},
		&gateTest{Id: 1914600935, Code: "E13", Date: "2024-07-23"},
		&gateTest{Id: 1914601021, Code: "A11", Date: "2024-07-25"},
		&gateTest{Id: 1763588293, Code: "F5", Date: "2022"},
		&gateTest{Id: 1930457221, Code: "F5", Date: "2024-07-25"},
	}

	ctx := context.Background()

	for _, gate := range tests {

		g, err := FindGateForDate(ctx, gate.Code, gate.Date)

		if err != nil {
			t.Fatalf("Failed to find current gate for %s, %v", gate.Code, err)
		}

		if g.WhosOnFirstId != gate.Id {
			t.Fatalf("Unexpected ID for gate %s. Got %d but expected %d", gate.Code, g.WhosOnFirstId, gate.Id)
		}
	}

}
