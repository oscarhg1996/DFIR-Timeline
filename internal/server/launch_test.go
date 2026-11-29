package server

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"
)

func newLaunchTestApplication(
	t *testing.T,
) *ApplicationServer {
	t.Helper()

	app, err := NewApplicationServer(
		"127.0.0.1:12345",
	)
	if err != nil {
		t.Fatal("application initialization failed")
	}

	t.Cleanup(app.sessions.revokeSession)

	return app
}

func TestLaunchURL(t *testing.T) {
	app := newLaunchTestApplication(t)

	target, err := app.LaunchURL(
		"127.0.0.1:12345",
	)
	if err != nil {
		t.Fatal("launch URL creation failed")
	}

	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatal("invalid launch URL")
	}

	if parsed.Scheme != "http" ||
		parsed.Host != "127.0.0.1:12345" ||
		parsed.Path != "/" ||
		parsed.RawQuery != "" {
		t.Error("unexpected launch URL structure")
	}

	prefix := "launch_token="

	if !strings.HasPrefix(parsed.Fragment, prefix) {
		t.Fatal("launch credential fragment missing")
	}

	token := strings.TrimPrefix(
		parsed.Fragment,
		prefix,
	)

	if len(token) != encodedTokenLength {
		t.Fatal("unexpected launch credential length")
	}

	if !tokensMatch(token, app.sessions.launchToken) {
		t.Error("incorrect launch credential")
	}
}

func TestLaunchURLRejectsInvalidHosts(t *testing.T) {
	hosts := []string{
		"",
		"127.0.0.1",
		"127.0.0.1:0",
		"127.0.0.1:65536",
		"127.0.0.1:abc",
		"127.0.0.1:012345",
		"localhost:12345",
		"0.0.0.0:12345",
		"192.168.1.10:12345",
		"example.com:12345",
		"[::1]:12345",
		"127.0.0.1:12345/path",
		"127.0.0.1:12345?test=1",
	}

	for _, host := range hosts {
		t.Run(host, func(t *testing.T) {
			app, err := NewApplicationServer(host)
			if err != nil {
				t.Fatal("application initialization failed")
			}

			defer app.sessions.revokeSession()

			target, err := app.LaunchURL(host)

			if !errors.Is(err, errInvalidLaunchHost) {
				t.Error("invalid launch host accepted")
			}

			if target != "" {
				t.Error("invalid host returned launch URL")
			}
		})
	}
}

func TestExpiredLaunchURL(t *testing.T) {
	app := newLaunchTestApplication(t)

	expiration := app.sessions.launchExpiresAt

	app.sessions.now = func() time.Time {
		return expiration
	}

	target, err := app.LaunchURL(
		"127.0.0.1:12345",
	)

	if !errors.Is(err, errLaunchUnavailable) {
		t.Error("expired launch credential remained available")
	}

	if target != "" {
		t.Error("expired credential returned a URL")
	}
}

func TestConsumedLaunchURL(t *testing.T) {
	app := newLaunchTestApplication(t)

	_, err := app.sessions.exchangeLaunchToken(
		app.sessions.launchToken,
	)
	if err != nil {
		t.Fatal("launch credential exchange failed")
	}

	target, err := app.LaunchURL(
		"127.0.0.1:12345",
	)

	if !errors.Is(err, errLaunchUnavailable) {
		t.Error("consumed launch credential remained available")
	}

	if target != "" {
		t.Error("consumed credential returned a URL")
	}
}

func TestRevokedLaunchURL(t *testing.T) {
	app := newLaunchTestApplication(t)

	app.sessions.revokeSession()

	target, err := app.LaunchURL(
		"127.0.0.1:12345",
	)

	if !errors.Is(err, errLaunchUnavailable) {
		t.Error("revoked launch credential remained available")
	}

	if target != "" {
		t.Error("revoked credential returned a URL")
	}
}

func TestLaunchURLDoesNotRenewCredential(t *testing.T) {
	app := newLaunchTestApplication(t)

	originalExpiry := app.sessions.launchExpiresAt

	first, err := app.LaunchURL(
		"127.0.0.1:12345",
	)
	if err != nil {
		t.Fatal("first launch URL creation failed")
	}

	second, err := app.LaunchURL(
		"127.0.0.1:12345",
	)
	if err != nil {
		t.Fatal("second launch URL creation failed")
	}

	if first != second {
		t.Error("launch credential unexpectedly changed")
	}

	if !app.sessions.launchExpiresAt.Equal(originalExpiry) {
		t.Error("launch credential expiration changed")
	}
}

func TestLaunchURLRejectsDifferentPort(t *testing.T) {
	app := newLaunchTestApplication(t)

	target, err := app.LaunchURL(
		"127.0.0.1:54321",
	)

	if !errors.Is(err, errInvalidLaunchHost) {
		t.Error("launch credential accepted a different port")
	}

	if target != "" {
		t.Error("launch credential exposed to another port")
	}
}

func TestLaunchURLInstanceIsolation(t *testing.T) {
	first, err := NewApplicationServer(
		"127.0.0.1:12345",
	)
	if err != nil {
		t.Fatal("first application initialization failed")
	}
	defer first.sessions.revokeSession()

	second, err := NewApplicationServer(
		"127.0.0.1:54321",
	)
	if err != nil {
		t.Fatal("second application initialization failed")
	}
	defer second.sessions.revokeSession()

	firstURL, err := first.LaunchURL(
		"127.0.0.1:12345",
	)
	if err != nil {
		t.Fatal("first launch URL creation failed")
	}

	secondURL, err := second.LaunchURL(
		"127.0.0.1:54321",
	)
	if err != nil {
		t.Fatal("second launch URL creation failed")
	}

	firstParsed, err := url.Parse(firstURL)
	if err != nil {
		t.Fatal("first URL parsing failed")
	}

	secondParsed, err := url.Parse(secondURL)
	if err != nil {
		t.Fatal("second URL parsing failed")
	}

	if firstParsed.Fragment == secondParsed.Fragment {
		t.Error("application instances share launch credentials")
	}

	target, err := first.LaunchURL(
		"127.0.0.1:54321",
	)

	if !errors.Is(err, errInvalidLaunchHost) ||
		target != "" {
		t.Error("cross-instance launch URL was not rejected")
	}
}
