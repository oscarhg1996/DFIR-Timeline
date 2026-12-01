package timeline

import (
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const (
	MaxReferencesPerEvent   = 20
	MaxReferenceURLLength   = 2048
	MaxReferenceLabelLength = 250
)

var ErrInvalidReference = errors.New(
	"invalid evidence URL reference",
)

type Reference struct {
	Label string `json:"label,omitempty"`
	URL   string `json:"url"`
}

func ValidReferenceURL(value string) bool {
	if !validText(
		value, MaxReferenceURLLength, true, false,
	) ||
		len(value) > MaxReferenceURLLength ||
		strings.TrimSpace(value) != value ||
		strings.Contains(value, "\\") {
		return false
	}

	for _, char := range value {
		if unicode.IsSpace(char) ||
			unicode.Is(unicode.Cf, char) {
			return false
		}
	}

	if !strings.HasPrefix(value, "https://") &&
		!strings.HasPrefix(value, "http://") {
		return false
	}

	parsed, err := url.Parse(value)

	if err != nil ||
		parsed.Opaque != "" ||
		parsed.User != nil ||
		parsed.Host == "" ||
		parsed.Hostname() == "" {
		return false
	}

	if strings.HasSuffix(parsed.Host, ":") {
		return false
	}

	if port := parsed.Port(); port != "" {
		number, err := strconv.Atoi(port)

		if err != nil || number < 1 || number > 65535 {
			return false
		}
	}

	// Reject escaped authority components that could
	// be interpreted differently by a web browser.
	authority := strings.SplitN(value, "://", 2)[1]
	authority = strings.SplitN(authority, "/", 2)[0]
	authority = strings.SplitN(authority, "?", 2)[0]
	authority = strings.SplitN(authority, "#", 2)[0]

	if strings.Contains(authority, "%") {
		return false
	}

	if parsed.Scheme != "https" &&
		parsed.Scheme != "http" {
		return false
	}

	// Reject encoded control characters and malformed
	// escape sequences without altering the stored URL.
	decoded, err := url.PathUnescape(value)

	if err != nil {
		return false
	}

	for _, char := range decoded {
		if char == '\\' ||
			unicode.IsControl(char) ||
			unicode.Is(unicode.Cf, char) ||
			char == '\ufffd' {
			return false
		}
	}

	return true
}

func (r Reference) Validate() error {
	if !validText(
		r.Label, MaxReferenceLabelLength, false, false,
	) ||
		strings.TrimSpace(r.Label) != r.Label ||
		!ValidReferenceURL(r.URL) {
		return ErrInvalidReference
	}

	for _, char := range r.Label {
		if unicode.Is(unicode.Cf, char) {
			return ErrInvalidReference
		}
	}

	return nil
}

func ValidateReferences(values []Reference) error {
	if len(values) > MaxReferencesPerEvent {
		return ErrInvalidReference
	}

	seen := make(map[string]bool)

	for _, reference := range values {
		if err := reference.Validate(); err != nil {
			return err
		}

		if seen[reference.URL] {
			return ErrInvalidReference
		}

		seen[reference.URL] = true
	}

	return nil
}

func cloneReferences(values []Reference) []Reference {
	if len(values) == 0 {
		return nil
	}

	return slices.Clone(values)
}
