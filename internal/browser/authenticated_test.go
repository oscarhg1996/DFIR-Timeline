package browser

import (
	"encoding/base64"
	"errors"
	"reflect"
	"testing"
)

func TestBrowserTargetValidation(t *testing.T) {
	const base = "http://127.0.0.1:12345/"

	token := base64.RawURLEncoding.EncodeToString(
		make([]byte, 32),
	)

	tests := []struct {
		name   string
		target string
		valid  bool
	}{
		{
			"Ordinary URL",
			base,
			true,
		},
		{
			"Authenticated URL",
			base + "#launch_token=" + token,
			true,
		},
		{
			"Malformed credential",
			base + "#launch_token=invalid",
			false,
		},
		{
			"External destination",
			"http://example.com/#launch_token=" + token,
			false,
		},
		{
			"Unexpected fragment",
			base + "#other",
			false,
		},
		{
			"Unexpected query",
			base + "?test=1",
			false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateBrowserTarget(tc.target)

			if tc.valid {
				if err != nil {
					t.Error("valid browser target rejected")
				}
				return
			}

			if !errors.Is(err, errInvalidURL) {
				t.Error("invalid browser target accepted")
			}
		})
	}
}

func TestAuthenticatedBrowserCommand(t *testing.T) {
	token := base64.RawURLEncoding.EncodeToString(
		make([]byte, 32),
	)

	target := "http://127.0.0.1:12345/#launch_token=" +
		token

	tests := []struct {
		platform string
		command  string
	}{
		{"darwin", "/usr/bin/open"},
		{"linux", "/usr/bin/xdg-open"},
	}

	for _, tc := range tests {
		t.Run(tc.platform, func(t *testing.T) {
			name, args, err := browserCommand(
				tc.platform,
				target,
			)

			if err != nil {
				t.Fatal("authenticated command creation failed")
			}

			if name != tc.command {
				t.Error("unexpected launcher executable")
			}

			if !reflect.DeepEqual(args, []string{target}) {
				t.Error("unexpected launcher arguments")
			}
		})
	}
}

func TestOpenAuthenticatedRejectsInvalidTargets(t *testing.T) {
	targets := []string{
		"",
		"http://127.0.0.1:12345/",
		"http://127.0.0.1:12345/#launch_token=invalid",
		"https://example.com/",
	}

	for _, target := range targets {
		if !errors.Is(
			OpenAuthenticated(target),
			errInvalidURL,
		) {
			t.Error("authenticated launcher accepted invalid target")
		}
	}
}

func TestOpenRejectsAuthenticatedTarget(t *testing.T) {
	token := base64.RawURLEncoding.EncodeToString(
		make([]byte, 32),
	)

	target := "http://127.0.0.1:12345/#launch_token=" +
		token

	if !errors.Is(Open(target), errInvalidURL) {
		t.Error("ordinary launcher accepted authenticated target")
	}
}
