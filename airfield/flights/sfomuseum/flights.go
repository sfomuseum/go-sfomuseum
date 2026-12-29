package sfomuseum

// Flight represents an SFO Museum flight record used in lookup tables.
type Flight struct {
	// WhosOnFirstId is the Who's On First ID of the flight.
	WhosOnFirstId int64 `json:"wof:id"`
	// SFOMuseumFlightId is the SFO Museum flight identifier.
	SFOMuseumFlightId string `json:"sfomuseum:flight_id"`
}
