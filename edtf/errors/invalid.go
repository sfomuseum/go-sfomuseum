package errors

import (
	"fmt"
)

// InvalidError is an error returned when an SFO Museum date string is invalid or unsupported.
type InvalidError struct{}

// Error returns the error message for an InvalidError.
func (e *InvalidError) Error() string {
	return fmt.Sprintf("Invalid or unsupported SFO Museum date string")
}

// Invalid returns a new InvalidError.
func Invalid() error {
	return &InvalidError{}
}

// IsInvalid reports whether e is an *InvalidError.
func IsInvalid(e error) bool {

	switch e.(type) {
	case *InvalidError:
		return true
	default:
		return false
	}
}
