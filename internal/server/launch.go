package server

import (
	"errors"
	"net"
	"net/url"
	"strconv"
)

var errLaunchUnavailable = errors.New(
	"application launch credential unavailable",
)

var errInvalidLaunchHost = errors.New(
	"invalid application launch host",
)

// LaunchURL returns the application's local URL with
// its temporary, single-use launch credential.
//
// The returned URL contains sensitive information and
// must never be written to logs.
func (s *ApplicationServer) LaunchURL(
	host string,
) (string, error) {
	if host != s.expectedHost {
		return "", errInvalidLaunchHost
	}

	hostname, portText, err := net.SplitHostPort(host)
	if err != nil || hostname != "127.0.0.1" {
		return "", errInvalidLaunchHost
	}

	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return "", errInvalidLaunchHost
	}

	expectedHost := net.JoinHostPort(
		"127.0.0.1",
		strconv.Itoa(port),
	)

	if host != expectedHost {
		return "", errInvalidLaunchHost
	}

	manager := s.sessions

	manager.mu.Lock()
	defer manager.mu.Unlock()

	if manager.launchToken == "" ||
		!manager.now().Before(manager.launchExpiresAt) {
		return "", errLaunchUnavailable
	}

	target := url.URL{
		Scheme: "http",
		Host:   expectedHost,
		Path:   "/",
		Fragment: "launch_token=" +
			manager.launchToken,
	}

	return target.String(), nil
}
