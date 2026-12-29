package terminals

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

func TestFindAllTerminalsForDateDisambiguatesBoundary(t *testing.T) {

	ctx := context.Background()

	lu := &stubLookup{
		results: []any{
			&Terminal{WhosOnFirstId: 1, Name: "T1", Inception: "2020-01-01", Cessation: "2024-06-17", IsCurrent: 0},
			&Terminal{WhosOnFirstId: 2, Name: "T1", Inception: "2024-06-17", Cessation: "..", IsCurrent: 1},
		},
	}

	got, err := FindTerminalForDateWithLookup(ctx, lu, "T1", "2024-06-17")

	if err != nil {
		t.Fatalf("Expected disambiguated terminal, got error: %v", err)
	}

	if got.WhosOnFirstId != 2 {
		t.Fatalf("Expected terminal 2, got %d", got.WhosOnFirstId)
	}

	historical := &stubLookup{
		results: []any{
			&Terminal{WhosOnFirstId: 10, Name: "T1", Inception: "2018-01-01", Cessation: "2021-11-09", IsCurrent: 0},
			&Terminal{WhosOnFirstId: 20, Name: "T1", Inception: "2021-11-09", Cessation: "2024-06-17", IsCurrent: 0},
		},
	}

	got, err = FindTerminalForDateWithLookup(ctx, historical, "T1", "2021-11-09")

	if err != nil {
		t.Fatalf("Expected historical disambiguated terminal, got error: %v", err)
	}

	if got.WhosOnFirstId != 20 {
		t.Fatalf("Expected terminal 20, got %d", got.WhosOnFirstId)
	}
}

type terminalTest struct {
	Id   int64
	Code string
	Date string
}

func TestFindCurrentTerminal(t *testing.T) {

	tests := map[string]int64{
		"T2": 1947304591,
	}

	ctx := context.Background()

	for code, id := range tests {

		g, err := FindCurrentTerminal(ctx, code)

		if err != nil {
			t.Fatalf("Failed to find current terminal for %s, %v", code, err)
		}

		if g.WhosOnFirstId != id {
			t.Fatalf("Unexpected ID for terminal %s. Got %d but expected %d", code, g.WhosOnFirstId, id)
		}
	}
}

func TestFindTerminalForDate(t *testing.T) {

	slog.SetLogLoggerLevel(slog.LevelDebug)

	tests := []*terminalTest{
		&terminalTest{Id: 1763588123, Code: "T2", Date: "2023"},
		&terminalTest{Id: 1914601197, Code: "T1", Date: "2024-07-23"},
	}

	ctx := context.Background()

	for _, terminal := range tests {

		g, err := FindTerminalForDate(ctx, terminal.Code, terminal.Date)

		if err != nil {
			t.Fatalf("Failed to find current terminal for %s, %v", terminal.Code, err)
		}

		if g.WhosOnFirstId != terminal.Id {
			t.Fatalf("Unexpected ID for terminal %s. Got %d but expected %d", terminal.Code, g.WhosOnFirstId, terminal.Id)
		}
	}

}
