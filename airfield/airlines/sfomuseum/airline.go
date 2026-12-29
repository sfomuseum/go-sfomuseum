package sfomuseum

import (
	"context"
	"fmt"
	"slices"

	"github.com/sfomuseum/go-sfomuseum/v2/airfield"
	"github.com/sfomuseum/go-sfomuseum/v2/airfield/airlines"
)

// Airline represents an SFO Museum airline record used in lookup tables.
type Airline struct {
	// WhosOnFirstId is the Who's On First ID of the airline.
	WhosOnFirstId int64 `json:"wof:id"`
	// Name is the Who's On First name of the airline.
	Name string `json:"wof:name"`
	// Role is the SFO Museum role assigned to the airline.
	Role string `json:"sfomuseum:airline_role"`
	// SFOMuseumId is the SFO Museum airline ID.
	SFOMuseumId int64 `json:"sfomuseum:airline_id"`
	// IATACode is the airline's IATA code, if known.
	IATACode string `json:"iata:code,omitempty"`
	// ICAOCode is the airline's ICAO code, if known.
	ICAOCode string `json:"icao:code,omitempty"`
	// ICAOCallsign is the airline's ICAO callsign, if known.
	ICAOCallsign string `json:"icao:callsign,omitempty"`
	// WikidataId is the airline's Wikidata ID, if known.
	WikidataId string `json:"wd:id,omitempty"`
	// IsCurrent is the mz:is_current flag indicating whether the airline is current.
	IsCurrent int64 `json:"mz:is_current"`
}

// String returns a formatted summary of the airline.
func (a *Airline) String() string {
	return fmt.Sprintf("%s %s %s \"%s\" %d (%d) (%s) Is current: %d", a.IATACode, a.ICAOCode, a.ICAOCallsign, a.Name, a.WhosOnFirstId, a.SFOMuseumId, a.WikidataId, a.IsCurrent)
}

// FindCurrentAirline returns the current Airline matching code using the default lookup table,
// optionally filtered by roles. It returns airlines.NotFound or airlines.MultipleCandidates
// if there is not exactly one match.
func FindCurrentAirline(ctx context.Context, code string, roles ...string) (*Airline, error) {

	lookup, err := NewSFOMuseumLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindCurrentAirlineWithLookup(ctx, lookup, code, roles...)
}

// FindCurrentAirlineWithLookup returns the current Airline matching code using lookup,
// optionally filtered by roles. It returns airlines.NotFound or airlines.MultipleCandidates
// if there is not exactly one match.
func FindCurrentAirlineWithLookup(ctx context.Context, lookup airfield.Lookup, code string, roles ...string) (*Airline, error) {

	current, err := FindAirlinesCurrentWithLookup(ctx, lookup, code)

	if err != nil {
		return nil, err
	}

	if len(roles) > 0 {

		candidates := make([]*Airline, 0)

		for _, a := range current {

			ok := slices.Contains(roles, a.Role)

			if ok {
				candidates = append(candidates, a)
			}
		}

		current = candidates
	}

	switch len(current) {
	case 0:
		return nil, airlines.NotFound{code}
	case 1:
		return current[0], nil
	default:
		return nil, airlines.MultipleCandidates{code}
	}

}

// FindAirlinesCurrent returns all Airline instances matching code that are marked as current
// using the default lookup table.
func FindAirlinesCurrent(ctx context.Context, code string) ([]*Airline, error) {

	lookup, err := NewSFOMuseumLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindAirlinesCurrentWithLookup(ctx, lookup, code)
}

// FindAirlinesCurrentWithLookup returns all Airline instances matching code that are marked as current
// using lookup.
func FindAirlinesCurrentWithLookup(ctx context.Context, lookup airfield.Lookup, code string) ([]*Airline, error) {

	rsp, err := lookup.Find(ctx, code)

	if err != nil {
		return nil, airlines.NotFound{code}
	}

	current := make([]*Airline, 0)

	for _, r := range rsp {

		g := r.(*Airline)

		// if g.IsCurrent == 0 {
		if g.IsCurrent != 1 {
			continue
		}

		current = append(current, g)
	}

	return current, nil
}
