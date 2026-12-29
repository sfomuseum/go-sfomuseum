package aircraft

import (
	"fmt"
)

// NotFound is returned when no aircraft matches the given code.
type NotFound struct{ Code string }

// Error returns the error message for NotFound.
func (e NotFound) Error() string {
	return fmt.Sprintf("Aircraft '%s' not found", e.Code)
}

// String returns the string representation of NotFound.
func (e NotFound) String() string {
	return e.Error()
}

// MultipleCandidates is returned when multiple aircraft match the given code.
type MultipleCandidates struct{ Code string }

// Error returns the error message for MultipleCandidates.
func (e MultipleCandidates) Error() string {
	return fmt.Sprintf("Multiple candidates for aircraft '%s'", e.Code)
}

// String returns the string representation of MultipleCandidates.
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
