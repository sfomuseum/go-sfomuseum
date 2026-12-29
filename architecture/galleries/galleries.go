// Package galleries provides methods for working with SFO Museum galleries at SFO.
package galleries

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/sfomuseum/go-edtf/cmp"
	"github.com/sfomuseum/go-sfomuseum/v2/architecture"
)

// Gallery represents an SFO Museum gallery at SFO.
type Gallery struct {
	// WhosOnFirstId is the Who's On First ID associated with this gallery.
	WhosOnFirstId int64 `json:"wof:id"`
	// SFOMuseumId is the SFO Museum ID associated with this gallery.
	SFOMuseumId int64 `json:"sfomuseum:id"`
	// MapId is the map label (ID) associated with this gallery.
	MapId string `json:"map_id"`
	// Name is the name of this gallery.
	Name string `json:"wof:name"`
	// Inception is the EDTF inception date for the gallery.
	Inception string `json:"edtf:inception"`
	// Cessation is the EDTF cessation date for the gallery.
	Cessation string `json:"edtf:cessation"`
	// IsCurrent is a Who's On First existential flag signaling the gallery's current status.
	IsCurrent int64 `json:"mz:is_current"`
}

// String returns a formatted summary string for the gallery.
func (g *Gallery) String() string {
	return fmt.Sprintf("%d#%d %s %s-%s (%d)", g.WhosOnFirstId, g.SFOMuseumId, g.Name, g.Inception, g.Cessation, g.IsCurrent)
}

// FindGalleryForDate returns the Gallery matching code that was active on date.
// Multiple matches return a MultipleCandidates error.
func FindGalleryForDate(ctx context.Context, code string, date string) (*Gallery, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindGalleryForDateWithLookup(ctx, lookup, code, date)
}

// FindAllGalleriesForDate returns all Galleries matching code that were active on date.
func FindAllGalleriesForDate(ctx context.Context, code string, date string) ([]*Gallery, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindAllGalleriesForDateWithLookup(ctx, lookup, code, date)
}

// FindCurrentGallery returns the current Gallery matching code.
// Multiple matches return a MultipleCandidates error.
func FindCurrentGallery(ctx context.Context, code string) (*Gallery, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindCurrentGalleryWithLookup(ctx, lookup, code)
}

// FindCurrentGalleryWithLookup returns the current Gallery matching code using lookup.
// Multiple matches return a MultipleCandidates error.
func FindCurrentGalleryWithLookup(ctx context.Context, lookup architecture.Lookup, code string) (*Gallery, error) {

	current, err := FindGalleriesCurrentWithLookup(ctx, lookup, code)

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

// FindGalleriesCurrent returns all Gallery instances matching code that are marked as current.
func FindGalleriesCurrent(ctx context.Context, code string) ([]*Gallery, error) {

	lookup, err := NewLookup(ctx, "")

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lookup, %w", err)
	}

	return FindGalleriesCurrentWithLookup(ctx, lookup, code)
}

// FindGalleriesCurrentWithLookup returns all Gallery instances matching code that are marked as current using lookup.
func FindGalleriesCurrentWithLookup(ctx context.Context, lookup architecture.Lookup, code string) ([]*Gallery, error) {

	rsp, err := lookup.Find(ctx, code)

	if err != nil {
		return nil, fmt.Errorf("Failed to find %s, %w", code, err)
	}

	current := make([]*Gallery, 0)

	for _, r := range rsp {

		g := r.(*Gallery)

		// if g.IsCurrent == 0 {
		if g.IsCurrent != 1 {
			continue
		}

		current = append(current, g)
	}

	return current, nil
}

// FindGalleryForDateWithLookup returns the Gallery matching code that was active on date using lookup.
// Multiple matches return a MultipleCandidates error.
func FindGalleryForDateWithLookup(ctx context.Context, lookup architecture.Lookup, code string, date string) (*Gallery, error) {

	galleries, err := FindAllGalleriesForDateWithLookup(ctx, lookup, code, date)

	if err != nil {
		return nil, err
	}

	switch len(galleries) {
	case 0:
		return nil, NotFound{code}
	case 1:
		return galleries[0], nil
	default:
		return nil, MultipleCandidates{code}
	}

}

// FindAllGalleriesForDateWithLookup returns all Galleries matching code that were active on date using lookup.
func FindAllGalleriesForDateWithLookup(ctx context.Context, lookup architecture.Lookup, code string, date string) ([]*Gallery, error) {

	rsp, err := lookup.Find(ctx, code)

	if err != nil {
		return nil, fmt.Errorf("Failed to find gallerys for code, %w", err)
	}

	galleries := make([]*Gallery, 0)

	for _, r := range rsp {

		g := r.(*Gallery)

		inception := g.Inception
		cessation := g.Cessation

		is_between, err := cmp.IsBetween(date, inception, cessation)

		if err != nil {
			slog.Debug("Failed to determine whether gallery matches date conditions", "code", code, "date", date, "gallery", g.Name, "inception", inception, "cessation", cessation, "error", err)
			continue
		}

		if !is_between {
			slog.Debug("Gallery does not match date conditions", "code", code, "date", date, "gallery", g.Name, "inception", inception, "cessation", cessation)
			continue
		}

		slog.Debug("Gallery DOES match date conditions", "code", code, "date", date, "gallery id", g.WhosOnFirstId, "gallery", g.Name, "inception", inception, "cessation", cessation)
		galleries = append(galleries, g)
	}

	if len(galleries) > 1 {

		/*

			Given the following scenario:

			2024/07/26 15:50:27 DEBUG Gallery DOES match date conditions code=42 date=2024-06-17 "gallery id"=1914589529 gallery="AML 06 AML Photography" inception=2021-11-09 cessation=2024-06-17
			2024/07/26 15:50:27 DEBUG Gallery DOES match date conditions code=42 date=2024-06-17 "gallery id"=1914601189 gallery="AML 06 AML Photography" inception=2024-06-17 cessation=..

			Where, by virtue of 2024-06-17 being "between" the end date of one gallery and the start date of another, then
			filter out matches that are not considered to be "current".

		*/

		current_galleries := make([]*Gallery, 0)

		for _, g := range galleries {

			if g.IsCurrent == 1 {
				current_galleries = append(current_galleries, g)
			}
		}

		if len(current_galleries) > 0 {
			galleries = current_galleries
		} else {

			/*

				But wait, there's more. What if the same situation exists (matching inception/cessation dates) but
				none of the candidate galleries are "current" ? In that situation give precedence to records whose
				inception date matches the date being queried against.

				2024/07/26 16:07:56 DEBUG Gallery DOES match date conditions code=3 date=2021-11-09 "gallery id"=1745882483 gallery="3E Gate 76" inception=2021-05-25 cessation=2021-11-09
				2024/07/26 16:07:56 DEBUG Gallery DOES match date conditions code=3 date=2021-11-09 "gallery id"=1763588523 gallery="F-03 Gate 76" inception=2021-11-09 cessation=2024-06-17

			*/

			starting_galleries := make([]*Gallery, 0)

			for _, g := range galleries {

				if g.Inception == date {
					starting_galleries = append(starting_galleries, g)
				}
			}

			if len(starting_galleries) > 0 {
				galleries = starting_galleries
			}
		}
	}

	slog.Debug("Return galleries", "code", code, "date", date, "count", len(galleries))
	return galleries, nil
}
