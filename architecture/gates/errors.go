package gates

import (
	"fmt"
)

// NotFound is returned when no gate matches the requested code.
type NotFound struct{ code string }

// Error returns the error message for a missing gate.
func (e NotFound) Error() string {
	return fmt.Sprintf("Gate '%s' not found", e.code)
}

// String returns the string representation of the error.
func (e NotFound) String() string {
	return e.Error()
}

// MultipleCandidates is returned when more than one gate matches the requested code.
type MultipleCandidates struct{ code string }

// Error returns the error message for multiple matching gates.
func (e MultipleCandidates) Error() string {
	return fmt.Sprintf("Multiple candidates for gate '%s'", e.code)
}

// String returns the string representation of the error.
func (e MultipleCandidates) String() string {
	return e.Error()
}

// IsNotFound reports whether e is a NotFound error.
func IsNotFound(e error) bool {

	switch e.(type) {
	case NotFound, *NotFound:
		return true
	default:
		return false
	}
}

// IsMultipleCandidates reports whether e is a MultipleCandidates error.
func IsMultipleCandidates(e error) bool {

	switch e.(type) {
	case MultipleCandidates, *MultipleCandidates:
		return true
	default:
		return false
	}
}
