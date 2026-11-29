package browser

import (
	"encoding/base64"
	"strings"
)

const launchFragmentPrefix = "launch_token="
const launchCredentialSize = 32
const launchCredentialLength = 43

// validateLaunchURL verifies the exact structure of an
// authentication URL without authenticating its credential.
func validateLaunchURL(target string) error {
	base, fragment, found := strings.Cut(
		target,
		"#",
	)

	if !found {
		return errInvalidURL
	}

	if err := validateURL(base); err != nil {
		return err
	}

	if !strings.HasPrefix(
		fragment,
		launchFragmentPrefix,
	) {
		return errInvalidURL
	}

	token := strings.TrimPrefix(
		fragment,
		launchFragmentPrefix,
	)

	if len(token) != launchCredentialLength {
		return errInvalidURL
	}

	decoded, err := base64.RawURLEncoding.Strict().
		DecodeString(token)

	if err != nil ||
		len(decoded) != launchCredentialSize {
		return errInvalidURL
	}

	if base64.RawURLEncoding.EncodeToString(decoded) != token {
		return errInvalidURL
	}

	return nil
}
