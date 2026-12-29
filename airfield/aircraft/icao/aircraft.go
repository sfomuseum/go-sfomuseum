package icao

import (
	"fmt"
)

// Aircraft represents an ICAO aircraft type record used in lookup tables.
type Aircraft struct {
	// ModelFullName is the full model name of the aircraft.
	ModelFullName string
	// Description is the ICAO aircraft type description code.
	Description string
	// WTC is the ICAO wake turbulence category of the aircraft.
	WTC string
	// Designator is the ICAO aircraft type designator.
	Designator string
	// ManufacturerCode is the ICAO manufacturer code.
	ManufacturerCode string
	// AircraftDescription is the human-readable aircraft description.
	AircraftDescription string
	// EngineCount is the number of engines on the aircraft.
	EngineCount string
	// EngineType is the type of engines on the aircraft.
	EngineType string
}

// String returns a formatted summary of the aircraft.
func (a *Aircraft) String() string {
	return fmt.Sprintf("%s %s \"%s\"", a.ManufacturerCode, a.Designator, a.ModelFullName)
}
