// Package campus provides methods for working with the SFO airport campus.
package campus

import (
	"context"
)

// Campus is a lightweight data structure representing the SFO campus with pointers to its descendants.
type Campus struct {
	Element `json:"-"`
	// WhosOnFirstId is the Who's On First ID for the campus.
	WhosOnFirstId int64 `json:"id"`
	// SFOId is the SFO identifier for the campus.
	SFOId string `json:"sfo:id"`
	// Complex is the terminal complex within the campus.
	Complex *Complex `json:"complex"`
	// Garages lists the parking garages within the campus.
	Garages []*Garage `json:"garages"`
	// Hotels lists the hotels within the campus.
	Hotels []*Hotel `json:"hotels"`
	// PublicArt lists the public art works directly under the campus.
	PublicArt []*PublicArt `json:"publicart,omitempty"`
}

// Id returns the Who's On First ID for the campus.
func (c *Campus) Id() int64 {
	return c.WhosOnFirstId
}

// AltId returns the SFO identifier for the campus.
func (c *Campus) AltId() string {
	return c.SFOId
}

// Placetype returns "campus".
func (c *Campus) Placetype() string {
	return "campus"
}

// Walk invokes cb for the campus complex and each garage, hotel, and public art element.
func (c *Campus) Walk(ctx context.Context, cb ElementCallbackFunc) error {

	if c.Complex != nil {
		err := cb(ctx, c.Complex)

		if err != nil {
			return err
		}
	}

	for _, g := range c.Garages {

		err := cb(ctx, g)

		if err != nil {
			return err
		}
	}

	for _, h := range c.Hotels {

		err := cb(ctx, h)

		if err != nil {
			return err
		}
	}

	for _, pa := range c.PublicArt {

		err := cb(ctx, pa)

		if err != nil {
			return err
		}
	}

	return nil
}
