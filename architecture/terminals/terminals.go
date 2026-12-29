// Package terminals provides methods for working with passenger terminals at SFO.
package terminals

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/sfomuseum/go-edtf/cmp"
	"github.com/sfomuseum/go-sfomuseum/v2/architecture"
)

// Terminals is a slice of Terminal pointers.
type Terminals []*Terminal

// Terminal represents a passenger terminal at SFO.
type Terminal struct {
	// WhosOnFirstId is the Who's On First ID associated with this terminal.
	WhosOnFirstId int64 `json:"wof:id"`
	// SFOMuseumId is the SFO Museum name/label for this terminal.
	SFOMuseumId string `json:"sfomuseum:terminal_id,omitempty"`
	// Name is the name of this terminal.
	Name string `json:"wof:name"`
	// IsCurrent is a Who's On First existential flag signaling the terminal's current status.
	IsCurrent int64 `json:"mz:is_current"`
	// PreferredNames lists the name:{LANG}_x_preferred names for this terminal.
	PreferredNames []string `json:"name:preferred,omitempty"`
	// VariantNames lists the name:{LANG}_x_variant names for this terminal.
	VariantNames []string `json:"name:variant,omitempty"`
	// Inception is the EDTF inception date for the terminal.
	Inception string `json:"edtf:inception"`
	// Cessation is the EDTF cessation date for the terminal.
	Cessation string `json:"edtf:cessation"`
}

// String returns a formatted summary string for the terminal.
func (g *Terminal) String() string {
	return fmt.Sprintf("%d %s %s-%s (%d)", g.WhosOnFirstId, g.Name, g.Inception, g.Cessation, g.IsCurrent)
}

// FindTerminalForDate returns the Terminal matching code that was active on date.
// Multiple matches return a MultipleCandidates error.
func FindTerminalForDate(ctx context.Context, code string, date string) (*Terminal, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindTerminalForDateWithLookup(ctx, lookup, code, date)
}

// FindAllTerminalsForDate returns all Terminals matching code that were active on date.
func FindAllTerminalsForDate(ctx context.Context, code string, date string) ([]*Terminal, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindAllTerminalsForDateWithLookup(ctx, lookup, code, date)
}

// FindCurrentTerminal returns the current Terminal matching code.
// Multiple matches return a MultipleCandidates error.
func FindCurrentTerminal(ctx context.Context, code string) (*Terminal, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindCurrentTerminalWithLookup(ctx, lookup, code)
}

// FindCurrentTerminalWithLookup returns the current Terminal matching code using lookup.
// Multiple matches return a MultipleCandidates error.
func FindCurrentTerminalWithLookup(ctx context.Context, lookup architecture.Lookup, code string) (*Terminal, error) {

	current, err := FindTerminalsCurrentWithLookup(ctx, lookup, code)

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

// FindTerminalsCurrent returns all Terminal instances matching code that are marked as current.
func FindTerminalsCurrent(ctx context.Context, code string) ([]*Terminal, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindTerminalsCurrentWithLookup(ctx, lookup, code)
}

// FindTerminalsCurrentWithLookup returns all Terminal instances matching code that are marked as current using lookup.
func FindTerminalsCurrentWithLookup(ctx context.Context, lookup architecture.Lookup, code string) ([]*Terminal, error) {

	rsp, err := lookup.Find(ctx, code)

	if err != nil {
		return nil, fmt.Errorf("Failed to find terminal '%s', %w", code, err)
	}

	current := make([]*Terminal, 0)

	for _, r := range rsp {

		g := r.(*Terminal)

		// if g.IsCurrent == 0 {
		if g.IsCurrent != 1 {
			continue
		}

		current = append(current, g)
	}

	return current, nil
}

// FindTerminalForDateWithLookup returns the Terminal matching code that was active on date using lookup.
// Multiple matches return a MultipleCandidates error.
func FindTerminalForDateWithLookup(ctx context.Context, lookup architecture.Lookup, code string, date string) (*Terminal, error) {

	terminals, err := FindAllTerminalsForDateWithLookup(ctx, lookup, code, date)

	if err != nil {
		return nil, err
	}

	switch len(terminals) {
	case 0:
		return nil, NotFound{code}
	case 1:
		return terminals[0], nil
	default:
		return nil, MultipleCandidates{code}
	}

}

// FindAllTerminalsForDateWithLookup returns all Terminals matching code that were active on date using lookup.
func FindAllTerminalsForDateWithLookup(ctx context.Context, lookup architecture.Lookup, code string, date string) ([]*Terminal, error) {

	rsp, err := lookup.Find(ctx, code)

	if err != nil {
		return nil, fmt.Errorf("Failed to find terminals for code, %w", err)
	}

	terminals := make([]*Terminal, 0)

	for _, r := range rsp {

		g := r.(*Terminal)

		inception := g.Inception
		cessation := g.Cessation

		is_between, err := cmp.IsBetween(date, inception, cessation)

		if err != nil {
			slog.Debug("Failed to determine whether terminal matches date conditions", "code", code, "date", date, "terminal", g.Name, "inception", inception, "cessation", cessation, "error", err)
			continue
		}

		if !is_between {
			slog.Debug("Terminal does not match date conditions", "code", code, "date", date, "terminal", g.Name, "inception", inception, "cessation", cessation)
			continue
		}

		slog.Debug("Terminal DOES match date conditions", "code", code, "date", date, "terminal", g.Name, "inception", inception, "cessation", cessation)
		terminals = append(terminals, g)
	}

	if len(terminals) > 1 {

		current_terminals := make([]*Terminal, 0)

		for _, term := range terminals {

			if term.IsCurrent == 1 {
				current_terminals = append(current_terminals, term)
			}
		}

		if len(current_terminals) > 0 {
			terminals = current_terminals
		} else {

			starting_terminals := make([]*Terminal, 0)

			for _, term := range terminals {

				if term.Inception == date {
					starting_terminals = append(starting_terminals, term)
				}
			}

			if len(starting_terminals) > 0 {
				terminals = starting_terminals
			}
		}
	}

	slog.Debug("Return terminals", "code", code, "date", date, "count", len(terminals))
	return terminals, nil
}
