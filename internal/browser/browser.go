package browser

import (
	"errors"
	"net/url"
	"runtime"
	"strconv"
)

var errInvalidURL = errors.New("invalid application URL")
var errUnsupportedPlatform = errors.New("unsupported operating system")
var errBrowserLaunch = errors.New("browser launch failed")

// validateURL accepts only canonical IPv4 loopback
// application URLs.
func validateURL(target string) error {
	parsed, err := url.Parse(target)
	if err != nil {
		return errInvalidURL
	}

	if parsed.Scheme != "http" ||
		parsed.Hostname() != "127.0.0.1" ||
		parsed.User != nil ||
		parsed.Opaque != "" ||
		parsed.Path != "/" ||
		parsed.RawQuery != "" ||
		parsed.ForceQuery ||
		parsed.Fragment != "" {
		return errInvalidURL
	}

	port, err := strconv.Atoi(parsed.Port())
	if err != nil || port < 1 || port > 65535 {
		return errInvalidURL
	}

	expected := "http://127.0.0.1:" +
		strconv.Itoa(port) + "/"

	if target != expected {
		return errInvalidURL
	}

	return nil
}

// browserCommand selects an approved executable
// for supported non-Windows platforms.
func browserCommand(
	platform string,
	target string,
) (string, []string, error) {
	if err := validateBrowserTarget(target); err != nil {
		return "", nil, err
	}

	switch platform {
	case "darwin":
		return "/usr/bin/open",
			[]string{target},
			nil

	case "linux":
		return "/usr/bin/xdg-open",
			[]string{target},
			nil

	default:
		return "", nil, errUnsupportedPlatform
	}
}

// Open requests that the operating system open
// the local application in the default browser.
func Open(target string) error {
	if err := validateURL(target); err != nil {
		return err
	}

	return openPlatform(runtime.GOOS, target)
}

// OpenAuthenticated opens the application using a
// strictly validated, credential-bearing launch URL.
//
// The target contains sensitive information and must
// never be logged.
func OpenAuthenticated(target string) error {
	if err := validateLaunchURL(target); err != nil {
		return err
	}

	return openPlatform(runtime.GOOS, target)
}

// validateBrowserTarget accepts either an ordinary
// application URL or a validated authentication URL.
func validateBrowserTarget(target string) error {
	if validateURL(target) == nil {
		return nil
	}

	return validateLaunchURL(target)
}
