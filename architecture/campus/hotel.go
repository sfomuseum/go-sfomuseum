package campus

import (
	"context"
	"io"

	"github.com/whosonfirst/go-reader/v2"
)

// Hotel is a lightweight data structure representing a hotel at SFO with pointers to its descendants.
type Hotel struct {
	Element `json:",omitempty"`
	// WhosOnFirstId is the Who's On First ID for this hotel.
	WhosOnFirstId int64 `json:"id"`
	// SFOId is the SFO identifier for this hotel.
	SFOId string `json:"sfo:id"`
	// PublicArt lists the public art works within this hotel.
	PublicArt []*PublicArt `json:"publicart,omitempty"`
}

// Id returns the Who's On First ID for this hotel.
func (h *Hotel) Id() int64 {
	return h.WhosOnFirstId
}

// AltId returns the SFO identifier for this hotel.
func (h *Hotel) AltId() string {
	return h.SFOId
}

// Placetype returns "hotel".
func (h *Hotel) Placetype() string {
	return "hotel"
}

// Walk invokes cb for each public art work in this hotel.
func (h *Hotel) Walk(ctx context.Context, cb ElementCallbackFunc) error {

	for _, pa := range h.PublicArt {

		err := cb(ctx, pa)

		if err != nil {
			return nil
		}
	}

	return nil
}

// AsTree writes an indented text representation of this hotel and its descendants to wr.
func (h *Hotel) AsTree(ctx context.Context, r reader.Reader, wr io.Writer, indent int) error {
	return elementTree(ctx, h, r, wr, indent)
}
