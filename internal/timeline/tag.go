package timeline

import (
	"errors"
	"slices"
	"strings"
	"unicode"
)

const (
	MaxTagsPerEvent = 20
	MaxTagLength    = 64
)

var ErrInvalidTag = errors.New("invalid event tag")

func ValidTag(value string) bool {
	if !validText(value, MaxTagLength, true, false) ||
		strings.TrimSpace(value) != value {
		return false
	}

	for _, char := range value {
		if unicode.Is(unicode.Cf, char) ||
			(unicode.IsSpace(char) && char != ' ') {
			return false
		}
	}

	return true
}

func ValidateTags(values []string) error {
	if len(values) > MaxTagsPerEvent {
		return ErrInvalidTag
	}

	for i, value := range values {
		if !ValidTag(value) {
			return ErrInvalidTag
		}

		for _, previous := range values[:i] {
			if strings.EqualFold(previous, value) {
				return ErrInvalidTag
			}
		}
	}

	return nil
}

func cloneTags(values []string) []string {
	if len(values) == 0 {
		return nil
	}

	return slices.Clone(values)
}
