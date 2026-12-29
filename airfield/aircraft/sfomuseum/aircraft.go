package sfomuseum

import (
	"context"
	"fmt"

	"github.com/sfomuseum/go-sfomuseum/v2/airfield"
	"github.com/sfomuseum/go-sfomuseum/v2/airfield/aircraft"
)

// Aircraft represents an SFO Museum aircraft record used in lookup tables.
type Aircraft struct {
	// WhosOnFirstId is the Who's On First ID of the aircraft.
	WhosOnFirstId int64 `json:"wof:id"`
	// Name is the Who's On First name of the aircraft.
	Name string `json:"wof:name"`
	// SFOMuseumId is the SFO Museum aircraft ID.
	SFOMuseumId int64 `json:"sfomuseum:aircraft_id"`
	// ICAODesignator is the aircraft's ICAO type designator, if known.
	ICAODesignator string `json:"icao:designator,omitempty"`
	// WikidataId is the aircraft's Wikidata ID, if known.
	WikidataId string `json:"wd:id,omitempty"`
	// IsCurrent is the mz:is_current flag indicating whether the aircraft is current.
	IsCurrent int64 `json:"mz:is_current"`
}

// String returns a formatted summary of the aircraft.
func (a *Aircraft) String() string {
	return fmt.Sprintf("%s \"%s\" %d (%d) (%s) Is current: %d", a.ICAODesignator, a.Name, a.WhosOnFirstId, a.SFOMuseumId, a.WikidataId, a.IsCurrent)
}

// FindCurrentAircraft returns the current Aircraft matching code using the default lookup table.
// It returns aircraft.NotFound or aircraft.MultipleCandidates if there is not exactly one match.
func FindCurrentAircraft(ctx context.Context, code string) (*Aircraft, error) {

	lookup, err := NewSFOMuseumLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindCurrentAircraftWithLookup(ctx, lookup, code)
}

// FindCurrentAircraftWithLookup returns the current Aircraft matching code using lookup.
// It returns aircraft.NotFound or aircraft.MultipleCandidates if there is not exactly one match.
func FindCurrentAircraftWithLookup(ctx context.Context, lookup airfield.Lookup, code string) (*Aircraft, error) {

	current, err := FindAircraftCurrentWithLookup(ctx, lookup, code)

	if err != nil {
		return nil, err
	}

	switch len(current) {
	case 0:
		return nil, aircraft.NotFound{code}
	case 1:
		return current[0], nil
	default:
		return nil, aircraft.MultipleCandidates{code}
	}

}

// FindAircraftCurrent returns all Aircraft instances matching code that are marked as current
// using the default lookup table.
func FindAircraftCurrent(ctx context.Context, code string) ([]*Aircraft, error) {

	lookup, err := NewSFOMuseumLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindAircraftCurrentWithLookup(ctx, lookup, code)
}

// FindAircraftCurrentWithLookup returns all Aircraft instances matching code that are marked as current
// using lookup.
func FindAircraftCurrentWithLookup(ctx context.Context, lookup airfield.Lookup, code string) ([]*Aircraft, error) {

	rsp, err := lookup.Find(ctx, code)

	if err != nil {
		return nil, aircraft.NotFound{code}
	}

	current := make([]*Aircraft, 0)

	for _, r := range rsp {

		g := r.(*Aircraft)

		// if g.IsCurrent == 0 {
		if g.IsCurrent != 1 {
			continue
		}

		current = append(current, g)
	}

	return current, nil
}
