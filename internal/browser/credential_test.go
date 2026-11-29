package browser

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestValidateLaunchURL(t *testing.T) {
	const base = "http://127.0.0.1:12345/"

	// Synthetic credential for format testing only.
	token := base64.RawURLEncoding.EncodeToString(
		make([]byte, 32),
	)

	tests := []struct {
		name   string
		target string
		valid  bool
	}{
		{"Valid launch URL", base + "#launch_token=" + token, true},
		{"Missing fragment", base, false},
		{"Empty fragment", base + "#", false},
		{"Missing credential", base + "#launch_token=", false},
		{"Incorrect fragment name", base + "#token=" + token, false},
		{"Short credential", base + "#launch_token=" + token[:42], false},
		{"Long credential", base + "#launch_token=" + token + "A", false},
		{"Padded credential", base + "#launch_token=" + token + "=", false},
		{"Invalid character", base + "#launch_token=!" + token[1:], false},
		{"Invalid Base64 trailing bits", base + "#launch_token=" + token[:42] + "B", false},
		{"Embedded whitespace", base + "#launch_token= " + token[1:], false},
		{"Duplicate fragment", base + "#launch_token=" + token + "#extra", false},
		{"Additional parameter", base + "#launch_token=" + token + "&other=1", false},
		{"Encoded credential", base + "#launch_token=%41" + token[1:], false},
		{"Query credential", base + "?launch_token=" + token, false},
		{"External host", "http://example.com:12345/#launch_token=" + token, false},
		{"Invalid port", "http://127.0.0.1:0/#launch_token=" + token, false},
		{"Noncanonical port", "http://127.0.0.1:012345/#launch_token=" + token, false},
		{"Unexpected path", base + "api/#launch_token=" + token, false},
		{"Control character", base + "#launch_token=" + token + "\n", false},
		{"Repeated delimiter", base + "##launch_token=" + token, false},
		{"Standard Base64 character", base + "#launch_token=" + strings.Repeat("+", 43), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateLaunchURL(tc.target)

			if tc.valid {
				if err != nil {
					t.Error("valid launch URL rejected")
				}
				return
			}

			if !errors.Is(err, errInvalidURL) {
				t.Error("invalid launch URL was not rejected")
			}
		})
	}
}

func TestRegularLauncherRejectsCredentialURL(t *testing.T) {
	token := base64.RawURLEncoding.EncodeToString(
		make([]byte, 32),
	)

	target := "http://127.0.0.1:12345/#launch_token=" +
		token

	if !errors.Is(
		validateURL(target),
		errInvalidURL,
	) {
		t.Error("regular URL validator accepted credentials")
	}
}
