package campus

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-reader/v2"
)

// BoardingArea is a lightweight data structure representing a boarding area at SFO with pointers to its descendants.
type BoardingArea struct {
	Element `json:",omitempty"`
	// WhosOnFirstId is the Who's On First ID for this boarding area.
	WhosOnFirstId int64 `json:"id"`
	// SFOId is the SFO identifier for this boarding area.
	SFOId string `json:"sfo:id"`
	// Gates lists the passenger gates within this boarding area.
	Gates []*Gate `json:"gates,omitempty"`
	// Checkpoints lists the security checkpoints within this boarding area.
	Checkpoints []*Checkpoint `json:"checkpoints,omitempty"`
	// Galleries lists the SFO Museum galleries within this boarding area.
	Galleries []*Gallery `json:"galleries,omitempty"`
	// PublicArt lists the public art works within this boarding area.
	PublicArt []*PublicArt `json:"publicart,omitempty"`
	// ObservationDecks lists the observation decks within this boarding area.
	ObservationDecks []*ObservationDeck `json:"observationdecks,omitempty"`
	// Museums lists the dedicated museum spaces within this boarding area (for example, AML).
	Museums []*Museum `json:"museums,omitempty"` // for example AML
}

// Id returns the Who's On First ID for this boarding area.
func (b *BoardingArea) Id() int64 {
	return b.WhosOnFirstId
}

// AltId returns the SFO identifier for this boarding area.
func (b *BoardingArea) AltId() string {
	return b.SFOId
}

// Placetype returns "boardingarea".
func (b *BoardingArea) Placetype() string {
	return "boardingarea"
}

// Walk invokes cb for each descendant element in this boarding area.
func (b *BoardingArea) Walk(ctx context.Context, cb ElementCallbackFunc) error {

	for _, g := range b.Gates {

		err := cb(ctx, g)

		if err != nil {
			return nil
		}
	}

	for _, cp := range b.Checkpoints {

		err := cb(ctx, cp)

		if err != nil {
			return nil
		}
	}

	for _, g := range b.Galleries {

		err := cb(ctx, g)

		if err != nil {
			return nil
		}
	}

	for _, pa := range b.PublicArt {

		err := cb(ctx, pa)

		if err != nil {
			return nil
		}
	}

	for _, od := range b.ObservationDecks {

		err := cb(ctx, od)

		if err != nil {
			return nil
		}
	}

	for _, m := range b.Museums {

		err := cb(ctx, m)

		if err != nil {
			return nil
		}
	}

	return nil
}

// AsTree writes an indented text representation of this boarding area and its descendants to wr.
func (b *BoardingArea) AsTree(ctx context.Context, r reader.Reader, wr io.Writer, indent int) error {

	return elementTree(ctx, b, r, wr, indent)

	b_id := b.WhosOnFirstId
	fmt.Fprintf(wr, "%s (boardingarea) %d %s\n", strings.Repeat("\t", indent), b_id, name(ctx, r, b_id))

	for _, g := range b.Gates {

		err := g.AsTree(ctx, r, wr, indent+1)

		if err != nil {
			return fmt.Errorf("Failed to encode gate as tree, %w", err)
		}
	}

	for _, c := range b.Checkpoints {

		err := c.AsTree(ctx, r, wr, indent+1)

		if err != nil {
			return fmt.Errorf("Failed to encode checkpoint as tree, %w", err)
		}
	}

	for _, g := range b.Galleries {

		err := g.AsTree(ctx, r, wr, indent+1)

		if err != nil {
			return fmt.Errorf("Failed to encode gallery as tree, %w", err)
		}
	}

	for _, p := range b.PublicArt {

		err := p.AsTree(ctx, r, wr, indent+1)

		if err != nil {
			return fmt.Errorf("Failed to encode public art as tree, %w", err)
		}
	}

	for _, o := range b.ObservationDecks {

		err := o.AsTree(ctx, r, wr, indent+1)

		if err != nil {
			return fmt.Errorf("Failed to encode observation deck as tree, %w", err)
		}
	}

	for _, m := range b.Museums {

		err := m.AsTree(ctx, r, wr, indent+1)

		if err != nil {
			return fmt.Errorf("Failed to encode museum as tree, %w", err)
		}
	}

	return nil

}

// DeriveBoardingAreas queries db for boarding area child records of id and populates their descendants.
func DeriveBoardingAreas(ctx context.Context, db *sql.DB, id int64) ([]*BoardingArea, error) {

	slog.Debug("Derive boarding areas", "parent", id)

	boardingarea_ids, err := findChildIDs(ctx, db, id, "boardingarea")

	if err != nil {
		return nil, fmt.Errorf("Failed to find any child records (boarding areas areas) for %d, %v", id, err)
	}

	boardingareas := make([]*BoardingArea, 0)

	for _, b_id := range boardingarea_ids {

		gates, err := DeriveGates(ctx, db, b_id)

		if err != nil {
			return nil, fmt.Errorf("Failed to derive gates for boarding area %d, %w", b_id, err)
		}

		checkpoints, err := DeriveCheckpoints(ctx, db, b_id)

		if err != nil {
			return nil, fmt.Errorf("Failed to derive check points for boarding area %d, %w", b_id, err)
		}

		galleries, err := DeriveGalleries(ctx, db, b_id)

		if err != nil {
			return nil, fmt.Errorf("Failed to derive galleries for boarding area %d, %w", b_id, err)
		}

		publicart, err := DerivePublicArt(ctx, db, b_id)

		if err != nil {
			return nil, fmt.Errorf("Failed to derive public art for boarding area %d, %w", b_id, err)
		}

		observation_decks, err := DeriveObservationDecks(ctx, db, b_id)

		if err != nil {
			return nil, fmt.Errorf("Failed to derive observation decks for boarding area %d, %w", b_id, err)
		}

		museums, err := DeriveMuseums(ctx, db, b_id)

		if err != nil {
			return nil, fmt.Errorf("Failed to derive museums for boarding area %d, %w", b_id, err)
		}

		b_body, err := loadFeatureWithDBAndChecks(ctx, db, b_id)

		if err != nil {
			return nil, fmt.Errorf("Failed to load feature for %d, %w", b_id, err)
		}

		if b_body == nil {
			continue
		}

		var sfoid string

		rsp := gjson.GetBytes(b_body, "properties.sfo:id")

		if rsp.Exists() {

			sfoid = rsp.String()

		} else {

			rsp := gjson.GetBytes(b_body, "properties.sfo:building_id")

			if !rsp.Exists() {
				return nil, fmt.Errorf("Missing sfo:building_id for boarding area %d", b_id)
			}

			sfoid = rsp.String()
		}

		name_rsp := gjson.GetBytes(b_body, "properties.wof:name")
		inception_rsp := gjson.GetBytes(b_body, "properties.edtf:inception")
		cessation_rsp := gjson.GetBytes(b_body, "properties.edtf:cessation")

		slog.Debug("Add boardinarea", "sfo id", sfoid, "id", b_id, "name", name_rsp.String(), "inception", inception_rsp.String(), "cessation", cessation_rsp.String())

		area := &BoardingArea{
			WhosOnFirstId: b_id,
			SFOId:         sfoid,
		}

		if len(gates) > 0 {
			area.Gates = gates
		}

		if len(checkpoints) > 0 {
			area.Checkpoints = checkpoints
		}

		if len(galleries) > 0 {
			area.Galleries = galleries
		}

		if len(publicart) > 0 {
			area.PublicArt = publicart
		}

		if len(observation_decks) > 0 {
			area.ObservationDecks = observation_decks
		}

		if len(museums) > 0 {
			area.Museums = museums
		}

		boardingareas = append(boardingareas, area)
	}

	return boardingareas, nil

}
