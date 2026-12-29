package galleries

import (
	"fmt"
)

// NotFound is returned when no gallery matches the requested code.
type NotFound struct{ code string }

// Error returns the error message for a missing gallery.
func (e NotFound) Error() string {
	return fmt.Sprintf("Gallery '%s' not found", e.code)
}

// String returns the string representation of the error.
func (e NotFound) String() string {
	return e.Error()
}

// MultipleCandidates is returned when more than one gallery matches the requested code.
type MultipleCandidates struct{ code string }

// Error returns the error message for multiple matching galleries.
func (e MultipleCandidates) Error() string {
	return fmt.Sprintf("Multiple candidates for gallery '%s'", e.code)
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
