//go:build !windows && !darwin

package storageconfig

import "errors"

var ErrInvalidLocation = errors.New(
	"custom storage validation is unavailable on this platform",
)

func ValidateLocation(directory string) error {
	return ErrInvalidLocation
}

func InspectLocation(directory string) error {
	return ErrInvalidLocation
}
