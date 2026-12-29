package sfomuseum

import (
	"context"
	"fmt"

	"github.com/sfomuseum/go-sfomuseum/v2/airfield"
	"github.com/sfomuseum/go-sfomuseum/v2/airfield/airports"
)

// Airport represents an SFO Museum airport record used in lookup tables.
type Airport struct {
	// WhosOnFirstId is the Who's On First ID of the airport.
	WhosOnFirstId int64 `json:"wof:id"`
	// Name is the Who's On First name of the airport.
	Name string `json:"wof:name"`
	// SFOMuseumId is the SFO Museum airport ID.
	SFOMuseumId int64 `json:"sfomuseum:airport_id"`
	// IATACode is the airport's IATA code.
	IATACode string `json:"iata:code"`
	// ICAOCode is the airport's ICAO code.
	ICAOCode string `json:"icao:code"`
	// WikidataId is the airport's Wikidata ID, if known.
	WikidataId string `json:"wd:id,omitempty"`
	// IsCurrent is the mz:is_current flag indicating whether the airport is current.
	IsCurrent int64 `json:"mz:is_current"`
}

// String returns a formatted summary of the airport.
func (a *Airport) String() string {
	return fmt.Sprintf("%s %s \"%s\" %d (%d) (%s) Is Current: %d", a.IATACode, a.ICAOCode, a.Name, a.WhosOnFirstId, a.SFOMuseumId, a.WikidataId, a.IsCurrent)
}

// FindCurrentAirport returns the current Airport matching code using the default lookup table.
// It returns airports.NotFound or airports.MultipleCandidates if there is not exactly one match.
func FindCurrentAirport(ctx context.Context, code string) (*Airport, error) {

	lookup, err := NewSFOMuseumLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindCurrentAirportWithLookup(ctx, lookup, code)
}

// FindCurrentAirportWithLookup returns the current Airport matching code using lookup.
// It returns airports.NotFound or airports.MultipleCandidates if there is not exactly one match.
func FindCurrentAirportWithLookup(ctx context.Context, lookup airfield.Lookup, code string) (*Airport, error) {

	current, err := FindAirportsCurrentWithLookup(ctx, lookup, code)

	if err != nil {
		return nil, err
	}

	switch len(current) {
	case 0:
		return nil, airports.NotFound{code}
	case 1:
		return current[0], nil
	default:
		return nil, airports.MultipleCandidates{code}
	}

}

// FindAirportsCurrent returns all Airport instances matching code that are marked as current
// using the default lookup table.
func FindAirportsCurrent(ctx context.Context, code string) ([]*Airport, error) {

	lookup, err := NewSFOMuseumLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindAirportsCurrentWithLookup(ctx, lookup, code)
}

// FindAirportsCurrentWithLookup returns all Airport instances matching code that are marked as current
// using lookup.
func FindAirportsCurrentWithLookup(ctx context.Context, lookup airfield.Lookup, code string) ([]*Airport, error) {

	rsp, err := lookup.Find(ctx, code)

	if err != nil {
		return nil, fmt.Errorf("Failed to find (sfomuseum) airport '%s', %w", code, err)
	}

	current := make([]*Airport, 0)

	for _, r := range rsp {

		g := r.(*Airport)

		// if g.IsCurrent == 0 {
		if g.IsCurrent != 1 {
			continue
		}

		current = append(current, g)
	}

	return current, nil
}
