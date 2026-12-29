package validate

import (
	"fmt"
)

// Options controls which validation checks ValidateWithOptions performs.
type Options struct {
	// ValidatePlacetype enables placetype validation via ValidatePlacetype.
	ValidatePlacetype bool
	// ValidateRepo enables wof:repo validation via ValidateRepo.
	ValidateRepo bool
	// ValidateSFOLevel enables sfo:level validation via ValidateSFOLevel.
	ValidateSFOLevel bool
}

// DefaultValidateOptions returns an Options instance with all validation checks enabled.
func DefaultValidateOptions() *Options {

	return &Options{
		ValidatePlacetype: true,
		ValidateRepo:      true,
		ValidateSFOLevel:  true,
	}
}

// Validate validates the GeoJSON feature in body using DefaultValidateOptions.
func Validate(body []byte) error {

	opts := DefaultValidateOptions()
	return ValidateWithOptions(body, opts)
}

// ValidateWithOptions validates the GeoJSON feature in body according to the checks
// enabled in options.
func ValidateWithOptions(body []byte, options *Options) error {

	if options.ValidatePlacetype {

		err := ValidatePlacetype(body)

		if err != nil {
			return fmt.Errorf("Failed to validate sfomuseum:placetype, %w", err)
		}
	}

	if options.ValidateRepo {

		err := ValidateRepo(body)

		if err != nil {
			return fmt.Errorf("Failed to validate wof:repo, %w", err)
		}
	}

	if options.ValidateSFOLevel {

		err := ValidateSFOLevel(body)

		if err != nil {
			return fmt.Errorf("Failed to validate sfo:level, %w", err)
		}
	}

	return nil
}
