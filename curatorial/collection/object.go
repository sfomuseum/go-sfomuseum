package collection

import (
	"context"
	"fmt"

	"github.com/sfomuseum/go-sfomuseum/v2/curatorial"
)

// Object represents an SFO Museum collection object record.
type Object struct {
	// WhosOnFirstId is the object's Who's On First identifier (`wof:id`).
	WhosOnFirstId int64 `json:"wof:id"`
	// Name is the object's Who's On First name (`wof:name`).
	Name string `json:"wof:name"`
	// SFOMuseumId is the object's SFO Museum identifier (`sfomuseum:object_id`).
	SFOMuseumId int64 `json:"sfomuseum:object_id"`
	// AccessionNumber is the object's accession number (`sfomuseum:accession_number`).
	AccessionNumber string `json:"sfomuseum:accession_number"`
	// CallNumber is the object's call number (`sfomuseum:callnumber`), if present.
	CallNumber string `json:"sfomuseum:callnumber,omitempty"`
	// IsCurrent is the object's Who's On First currency flag (`mz:is_current`).
	IsCurrent int64 `json:"mz:is_current"`
}

// String returns a formatted summary of the collection object.
func (w *Object) String() string {
	return fmt.Sprintf("\"%s\"  %s %d (%d)", w.Name, w.AccessionNumber, w.WhosOnFirstId, w.SFOMuseumId)
}

// FindCurrentObject returns the current Object matching code.
// It returns a NotFound error if no current match exists or a MultipleCandidates error if more than one match exists.
func FindCurrentObject(ctx context.Context, code string) (*Object, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindCurrentObjectWithLookup(ctx, lookup, code)
}

// FindCurrentObjectWithLookup returns the current Object matching code using a custom curatorial.Lookup instance.
// It returns a NotFound error if no current match exists or a MultipleCandidates error if more than one match exists.
func FindCurrentObjectWithLookup(ctx context.Context, lookup curatorial.Lookup, code string) (*Object, error) {

	current, err := FindObjectsCurrentWithLookup(ctx, lookup, code)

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

// FindObjectsCurrent returns all Object instances matching code that are marked as current.
func FindObjectsCurrent(ctx context.Context, code string) ([]*Object, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindObjectsCurrentWithLookup(ctx, lookup, code)
}

// FindObjectsCurrentWithLookup returns all Object instances matching code that are marked as current using a custom curatorial.Lookup instance.
func FindObjectsCurrentWithLookup(ctx context.Context, lookup curatorial.Lookup, code string) ([]*Object, error) {

	rsp, err := lookup.Find(ctx, code)

	if err != nil {
		return nil, NotFound{code}
	}

	current := make([]*Object, 0)

	for _, r := range rsp {

		g := r.(*Object)

		// if g.IsCurrent == 0 {
		if g.IsCurrent != 1 {
			continue
		}

		current = append(current, g)
	}

	return current, nil
}
