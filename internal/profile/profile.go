package profile

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	SchemaVersion = 1
	MaxNameLength = 100
)

var (
	ErrInvalidName = errors.New("invalid investigator name")
	ErrInvalidPIN  = errors.New("PIN must contain 4 to 12 digits")
)

// Investigator represents the application's local investigator.
type Investigator struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

// NewInvestigator validates and normalizes investigator names.
func NewInvestigator(
	firstName string,
	lastName string,
) (Investigator, error) {
	firstName = strings.TrimSpace(firstName)
	lastName = strings.TrimSpace(lastName)

	if !validName(firstName) || !validName(lastName) {
		return Investigator{}, ErrInvalidName
	}

	return Investigator{
		FirstName: firstName,
		LastName:  lastName,
	}, nil
}

// FullName returns the investigator's display name.
func (i Investigator) FullName() string {
	return i.FirstName + " " + i.LastName
}

func validName(value string) bool {
	if !utf8.ValidString(value) {
		return false
	}

	length := utf8.RuneCountInString(value)

	if length == 0 || length > MaxNameLength {
		return false
	}

	hasLetter := false

	for _, char := range value {
		if unicode.IsLetter(char) {
			hasLetter = true
			continue
		}

		if unicode.IsMark(char) ||
			char == ' ' ||
			char == '-' ||
			char == '\'' ||
			char == '\u2019' ||
			char == '.' {
			continue
		}

		return false
	}

	return hasLetter
}

// ValidPIN accepts exactly 4 to 12 ASCII digits.
func ValidPIN(pin string) bool {
	if len(pin) < 4 || len(pin) > 12 {
		return false
	}

	for _, char := range pin {
		if char < '0' || char > '9' {
			return false
		}
	}

	return true
}
