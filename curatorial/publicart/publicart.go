package publicart

import (
	"context"
	"fmt"

	"github.com/sfomuseum/go-sfomuseum/v2/curatorial"
)

// PublicArtWork represents an SFO Museum public art work record.
type PublicArtWork struct {
	// WhosOnFirstId is the public art work's Who's On First identifier (`wof:id`).
	WhosOnFirstId int64 `json:"wof:id"`
	// Name is the public art work's Who's On First name (`wof:name`).
	Name string `json:"wof:name"`
	// SFOMuseumId is the public art work's SFO Museum object identifier (`sfomuseum:object_id`).
	SFOMuseumId int64 `json:"sfomuseum:object_id"`
	// MapId is the public art work's map identifier (`sfomuseum:map_id`).
	MapId string `json:"sfomuseum:map_id"`
	// IsCurrent is the public art work's Who's On First currency flag (`mz:is_current`).
	IsCurrent int64 `json:"mz:is_current"`
}

// String returns a formatted summary of the public art work.
func (w *PublicArtWork) String() string {
	return fmt.Sprintf("\"%s\" %d (%d) (%s) Is current: %d", w.Name, w.WhosOnFirstId, w.SFOMuseumId, w.MapId, w.IsCurrent)
}

// FindCurrentPublicArtWork returns the current PublicArtWork matching code.
// It returns a NotFound error if no current match exists or a MultipleCandidates error if more than one match exists.
func FindCurrentPublicArtWork(ctx context.Context, code string) (*PublicArtWork, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindCurrentPublicArtWorkWithLookup(ctx, lookup, code)
}

// FindCurrentPublicArtWorkWithLookup returns the current PublicArtWork matching code using a custom curatorial.Lookup instance.
// It returns a NotFound error if no current match exists or a MultipleCandidates error if more than one match exists.
func FindCurrentPublicArtWorkWithLookup(ctx context.Context, lookup curatorial.Lookup, code string) (*PublicArtWork, error) {

	current, err := FindPublicArtWorksCurrentWithLookup(ctx, lookup, code)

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

// FindPublicArtWorksCurrent returns all PublicArtWork instances matching code that are marked as current.
func FindPublicArtWorksCurrent(ctx context.Context, code string) ([]*PublicArtWork, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindPublicArtWorksCurrentWithLookup(ctx, lookup, code)
}

// FindPublicArtWorksCurrentWithLookup returns all PublicArtWork instances matching code that are marked as current using a custom curatorial.Lookup instance.
func FindPublicArtWorksCurrentWithLookup(ctx context.Context, lookup curatorial.Lookup, code string) ([]*PublicArtWork, error) {

	rsp, err := lookup.Find(ctx, code)

	if err != nil {
		return nil, NotFound{code}
	}

	current := make([]*PublicArtWork, 0)

	for _, r := range rsp {

		g := r.(*PublicArtWork)

		// if g.IsCurrent == 0 {
		if g.IsCurrent != 1 {
			continue
		}

		current = append(current, g)
	}

	return current, nil
}
