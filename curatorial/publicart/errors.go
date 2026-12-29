package publicart

import (
	"fmt"
)

// NotFound is an error returned when a public art work cannot be found for a given lookup code.
type NotFound struct{ code string }

// Error returns the error message for a NotFound error.
func (e NotFound) Error() string {
	return fmt.Sprintf("Public art work '%s' not found", e.code)
}

// String returns the string representation of a NotFound error.
func (e NotFound) String() string {
	return e.Error()
}

// MultipleCandidates is an error returned when a lookup code matches more than one public art work.
type MultipleCandidates struct{ code string }

// Error returns the error message for a MultipleCandidates error.
func (e MultipleCandidates) Error() string {
	return fmt.Sprintf("Multiple candidates for public art work '%s'", e.code)
}

// String returns the string representation of a MultipleCandidates error.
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
