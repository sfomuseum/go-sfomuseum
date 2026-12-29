package flysfo

import (
	"fmt"
)

// Airline represents a FlySFO airline record used in lookup tables.
type Airline struct {
	// WhosOnFirstId is the Who's On First ID of the airline.
	WhosOnFirstId int64 `json:"wof:id"`
	// Name is the Who's On First name of the airline.
	Name string `json:"wof:name"`
	// FlysfoID is the FlySFO airline identifier.
	FlysfoID string `json:"flysfo:airline_id"`
	// IATACode is the airline's IATA code, if known.
	IATACode string `json:"iata:code,omitempty"`
	// ICAOCode is the airline's ICAO code, if known.
	ICAOCode string `json:"icao:code,omitempty"`
}

// String returns a formatted summary of the airline.
func (a *Airline) String() string {
	return fmt.Sprintf("%s %s \"%s\" %d", a.IATACode, a.ICAOCode, a.Name, a.WhosOnFirstId)
}
