// Package gates provides methods for working with boarding gates at SFO.
package gates

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/sfomuseum/go-edtf/cmp"
	"github.com/sfomuseum/go-sfomuseum/v2/architecture"
)

// Gates is a slice of Gate pointers.
type Gates []*Gate

// Gate represents a passenger gate at SFO.
type Gate struct {
	// WhosOnFirstId is the Who's On First ID associated with this gate.
	WhosOnFirstId int64 `json:"wof:id"`
	// Name is the name of this gate.
	Name string `json:"wof:name"`
	// IsCurrent is a Who's On First existential flag signaling the gate's current status.
	IsCurrent int64 `json:"mz:is_current"`
	// Inception is the EDTF inception date for the gate.
	Inception string `json:"edtf:inception"`
	// Cessation is the EDTF cessation date for the gate.
	Cessation string `json:"edtf:cessation"`
}

// String returns a formatted summary string for the gate.
func (g *Gate) String() string {
	return fmt.Sprintf("%d %s %s-%s (%d)", g.WhosOnFirstId, g.Name, g.Inception, g.Cessation, g.IsCurrent)
}

// FindGateForDate returns the Gate matching code that was active on date.
// Multiple matches return a MultipleCandidates error.
func FindGateForDate(ctx context.Context, code string, date string) (*Gate, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindGateForDateWithLookup(ctx, lookup, code, date)
}

// FindAllGatesForDate returns all Gates matching code that were active on date.
func FindAllGatesForDate(ctx context.Context, code string, date string) ([]*Gate, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindAllGatesForDateWithLookup(ctx, lookup, code, date)
}

// FindCurrentGate returns the current Gate matching code.
// Multiple matches return a MultipleCandidates error.
func FindCurrentGate(ctx context.Context, code string) (*Gate, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindCurrentGateWithLookup(ctx, lookup, code)
}

// FindCurrentGateWithLookup returns the current Gate matching code using lookup.
// Multiple matches return a MultipleCandidates error.
func FindCurrentGateWithLookup(ctx context.Context, lookup architecture.Lookup, code string) (*Gate, error) {

	current, err := FindGatesCurrentWithLookup(ctx, lookup, code)

	if err != nil {
		return nil, err
	}

	switch len(current) {
	case 0:
		return nil, NotFound{code}
	case 1:
		return current[0], nil
	default:
		return nil, MultipleCandidates{code}
	}

}

// FindGatesCurrent returns all Gate instances matching code that are marked as current.
func FindGatesCurrent(ctx context.Context, code string) ([]*Gate, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindGatesCurrentWithLookup(ctx, lookup, code)
}

// FindGatesCurrentWithLookup returns all Gate instances matching code that are marked as current using lookup.
func FindGatesCurrentWithLookup(ctx context.Context, lookup architecture.Lookup, code string) ([]*Gate, error) {

	rsp, err := lookup.Find(ctx, code)

	if err != nil {
		return nil, fmt.Errorf("Failed to find gate '%s', %w", code, err)
	}

	current := make([]*Gate, 0)

	for _, r := range rsp {

		g := r.(*Gate)

		// if g.IsCurrent == 0 {
		if g.IsCurrent != 1 {
			continue
		}

		current = append(current, g)
	}

	return current, nil
}

// FindGateForDateWithLookup returns the Gate matching code that was active on date using lookup.
// Multiple matches return a MultipleCandidates error.
func FindGateForDateWithLookup(ctx context.Context, lookup architecture.Lookup, code string, date string) (*Gate, error) {

	gates, err := FindAllGatesForDateWithLookup(ctx, lookup, code, date)

	if err != nil {
		return nil, err
	}

	switch len(gates) {
	case 0:
		return nil, NotFound{code}
	case 1:
		return gates[0], nil
	default:
		return nil, MultipleCandidates{code}
	}

}

// FindAllGatesForDateWithLookup returns all Gates matching code that were active on date using lookup.
func FindAllGatesForDateWithLookup(ctx context.Context, lookup architecture.Lookup, code string, date string) ([]*Gate, error) {

	rsp, err := lookup.Find(ctx, code)

	if err != nil {
		return nil, fmt.Errorf("Failed to find gates for code, %w", err)
	}

	gates := make([]*Gate, 0)

	for _, r := range rsp {

		g := r.(*Gate)

		inception := g.Inception
		cessation := g.Cessation

		is_between, err := cmp.IsBetween(date, inception, cessation)

		if err != nil {
			slog.Debug("Failed to determine whether gate matches date conditions", "code", code, "date", date, "gate", g.Name, "inception", inception, "cessation", cessation, "error", err)
			continue
		}

		if !is_between {
			slog.Debug("Gate does not match date conditions", "id", g.WhosOnFirstId, "code", code, "date", date, "gate", g.Name, "inception", inception, "cessation", cessation)
			continue
		}

		slog.Debug("Gate DOES match date conditions", "id", g.WhosOnFirstId, "code", code, "date", date, "gate", g.Name, "inception", inception, "cessation", cessation)

		gates = append(gates, g)
	}

	if len(gates) > 1 {

		current_gates := make([]*Gate, 0)

		for _, g := range gates {

			if g.IsCurrent == 1 {
				current_gates = append(current_gates, g)
			}
		}

		if len(current_gates) > 0 {
			gates = current_gates
		} else {

			starting_gates := make([]*Gate, 0)

			for _, g := range gates {

				if g.Inception == date {
					starting_gates = append(starting_gates, g)
				}
			}

			if len(starting_gates) > 0 {
				gates = starting_gates
			}
		}
	}

	slog.Debug("Return gates", "code", code, "date", date, "count", len(gates))
	return gates, nil
}
