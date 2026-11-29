package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

const maxDepth = 64

var ErrInvalidJSON = errors.New(
	"invalid or ambiguous JSON",
)

// Validate rejects duplicate object properties,
// invalid UTF-8, excessive nesting and trailing values.
func Validate(data []byte) error {
	if !utf8.Valid(data) {
		return ErrInvalidJSON
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	if err := validateValue(decoder, 0); err != nil {
		return ErrInvalidJSON
	}

	if _, err := decoder.Token(); err != io.EOF {
		return ErrInvalidJSON
	}

	return nil
}

func validateValue(
	decoder *json.Decoder,
	depth int,
) error {
	if depth > maxDepth {
		return ErrInvalidJSON
	}

	token, err := decoder.Token()

	if err != nil {
		return err
	}

	switch token {
	case json.Delim('{'):
		keys := make(map[string]struct{})

		for decoder.More() {
			token, err := decoder.Token()

			if err != nil {
				return err
			}

			key, ok := token.(string)

			if !ok {
				return ErrInvalidJSON
			}

			normalized := strings.ToUpper(key)

			if _, exists := keys[normalized]; exists {
				return ErrInvalidJSON
			}

			keys[normalized] = struct{}{}

			if err := validateValue(
				decoder,
				depth+1,
			); err != nil {
				return err
			}
		}

		end, err := decoder.Token()

		if err != nil || end != json.Delim('}') {
			return ErrInvalidJSON
		}

	case json.Delim('['):
		for decoder.More() {
			if err := validateValue(
				decoder,
				depth+1,
			); err != nil {
				return err
			}
		}

		end, err := decoder.Token()

		if err != nil || end != json.Delim(']') {
			return ErrInvalidJSON
		}
	}

	return nil
}
