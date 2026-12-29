package campus

import (
	"context"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"
)

func TestCampusWalkNilComplex(t *testing.T) {

	ctx := context.Background()

	c := &Campus{
		WhosOnFirstId: 10,
		SFOId:         "SFO",
		Garages: []*Garage{
			{WhosOnFirstId: 20, SFOId: "G1"},
		},
		Hotels: []*Hotel{
			{WhosOnFirstId: 30, SFOId: "H1"},
		},
		PublicArt: []*PublicArt{
			{WhosOnFirstId: 40, SFOId: "PA1"},
		},
	}

	seen := make([]int64, 0)

	cb := func(ctx context.Context, el Element) error {
		seen = append(seen, el.Id())
		return nil
	}

	err := c.Walk(ctx, cb)

	if err != nil {
		t.Fatalf("Expected nil error, got %v", err)
	}

	if len(seen) != 3 {
		t.Fatalf("Expected 3 visited elements, got %d (%v)", len(seen), seen)
	}
}

func TestCampusWalkPropagatesErrors(t *testing.T) {

	ctx := context.Background()
	sentinel := errors.New("walk failed")

	cb := func(ctx context.Context, el Element) error {
		return sentinel
	}

	elements := []Element{
		&BoardingArea{
			Gates: []*Gate{{WhosOnFirstId: 1}},
		},
		&CommonArea{
			Galleries: []*Gallery{{WhosOnFirstId: 2}},
		},
		&ObservationDeck{
			Galleries: []*Gallery{{WhosOnFirstId: 3}},
		},
		&Museum{
			PublicArt: []*PublicArt{{WhosOnFirstId: 4}},
		},
		&Garage{
			PublicArt: []*PublicArt{{WhosOnFirstId: 5}},
		},
		&Hotel{
			PublicArt: []*PublicArt{{WhosOnFirstId: 6}},
		},
	}

	for _, el := range elements {
		err := el.Walk(ctx, cb)

		if !errors.Is(err, sentinel) {
			t.Fatalf("Expected %s.Walk to return sentinel error, got %v", el.Placetype(), err)
		}
	}
}

func TestCampusPublicArtJSONTag(t *testing.T) {

	c := &Campus{
		WhosOnFirstId: 10,
		SFOId:         "SFO",
		PublicArt: []*PublicArt{
			{WhosOnFirstId: 40, SFOId: "PA1"},
		},
	}

	body, err := json.Marshal(c)

	if err != nil {
		t.Fatalf("Failed to marshal Campus, %v", err)
	}

	text := string(body)

	if !strings.Contains(text, `"publicart"`) {
		t.Fatalf("Expected JSON key \"publicart\", got %s", text)
	}

	if strings.Contains(text, `"buildings"`) {
		t.Fatalf("Unexpected legacy JSON key \"buildings\" in %s", text)
	}
}
