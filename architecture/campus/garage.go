package campus

import (
	"context"
	"io"

	"github.com/whosonfirst/go-reader/v2"
)

// Garage is a lightweight data structure representing a parking garage at SFO with pointers to its descendants.
type Garage struct {
	Element `json:",omitempty"`
	// WhosOnFirstId is the Who's On First ID for this garage.
	WhosOnFirstId int64 `json:"id"`
	// SFOId is the SFO identifier for this garage.
	SFOId string `json:"sfo:id"`
	// PublicArt lists the public art works within this garage.
	PublicArt []*PublicArt `json:"publicart,omitempty"`
}

// Id returns the Who's On First ID for this garage.
func (g *Garage) Id() int64 {
	return g.WhosOnFirstId
}

// AltId returns the SFO identifier for this garage.
func (g *Garage) AltId() string {
	return g.SFOId
}

// Placetype returns "garage".
func (g *Garage) Placetype() string {
	return "garage"
}

// Walk invokes cb for each public art work in this garage.
func (g *Garage) Walk(ctx context.Context, cb ElementCallbackFunc) error {

	for _, pa := range g.PublicArt {

		err := cb(ctx, pa)

		if err != nil {
			return nil
		}
	}

	return nil
}

// AsTree writes an indented text representation of this garage and its descendants to wr.
func (g *Garage) AsTree(ctx context.Context, r reader.Reader, wr io.Writer, indent int) error {
	return elementTree(ctx, g, r, wr, indent)
}
