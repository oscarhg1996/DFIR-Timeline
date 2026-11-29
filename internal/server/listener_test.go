package server

import (
	"errors"
	"net"
	"testing"
)

func newListenerTestApplication(
	t *testing.T,
	host string,
) *ApplicationServer {
	t.Helper()

	app, err := NewApplicationServer(host)
	if err != nil {
		t.Fatal("application initialization failed")
	}

	t.Cleanup(app.sessions.revokeSession)

	return app
}

func TestApplicationAcceptsMatchingListener(t *testing.T) {
	listener, err := NewListener()
	if err != nil {
		t.Fatal("listener initialization failed")
	}
	defer listener.Close()

	app := newListenerTestApplication(
		t,
		listener.Addr().String(),
	)

	if err := app.validateListener(listener); err != nil {
		t.Error("valid application listener rejected")
	}
}

func TestApplicationRejectsMismatchedListener(t *testing.T) {
	first, err := NewListener()
	if err != nil {
		t.Fatal("first listener initialization failed")
	}
	defer first.Close()

	second, err := NewListener()
	if err != nil {
		t.Fatal("second listener initialization failed")
	}
	defer second.Close()

	app := newListenerTestApplication(
		t,
		first.Addr().String(),
	)

	if !errors.Is(
		app.validateListener(second),
		errInvalidListener,
	) {
		t.Error("listener with incorrect port accepted")
	}
}

func TestApplicationRejectsUnsafeAddresses(t *testing.T) {
	tests := []struct {
		name string
		ip   net.IP
	}{
		{"Wildcard IPv4", net.IPv4zero},
		{"Wildcard IPv6", net.IPv6zero},
		{"Private IPv4", net.ParseIP("192.168.1.10")},
		{"IPv6 loopback", net.IPv6loopback},
		{"Alternative loopback", net.ParseIP("127.0.0.2")},
		{"Missing IP", nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			address := &net.TCPAddr{
				IP:   tc.ip,
				Port: 12345,
			}

			app := newListenerTestApplication(
				t,
				address.String(),
			)

			if !errors.Is(
				app.validateListenerAddress(address),
				errInvalidListener,
			) {
				t.Error("unsafe listener address accepted")
			}
		})
	}
}

func TestApplicationRejectsNilListener(t *testing.T) {
	app := newListenerTestApplication(
		t,
		"127.0.0.1:12345",
	)

	if !errors.Is(
		app.validateListener(nil),
		errInvalidListener,
	) {
		t.Error("nil listener accepted")
	}

	var typedNil *net.TCPListener

	if !errors.Is(
		app.validateListener(typedNil),
		errInvalidListener,
	) {
		t.Error("typed nil listener accepted")
	}
}

func TestRejectedListenerRevokesCredentials(t *testing.T) {
	first, err := NewListener()
	if err != nil {
		t.Fatal("first listener initialization failed")
	}
	defer first.Close()

	second, err := NewListener()
	if err != nil {
		t.Fatal("second listener initialization failed")
	}
	defer second.Close()

	app := newListenerTestApplication(
		t,
		first.Addr().String(),
	)

	launchToken := app.sessions.launchToken

	sessionToken, err := app.sessions.exchangeLaunchToken(
		launchToken,
	)
	if err != nil {
		t.Fatal("session initialization failed")
	}

	if !app.sessions.validateSession(sessionToken) {
		t.Fatal("session initialization was invalid")
	}

	err = app.Serve(second)

	if !errors.Is(err, errInvalidListener) {
		t.Fatal("Serve did not reject mismatched listener")
	}

	if app.sessions.validateSession(sessionToken) {
		t.Error("session remained valid after listener rejection")
	}

	target, err := app.LaunchURL(
		first.Addr().String(),
	)

	if !errors.Is(err, errLaunchUnavailable) ||
		target != "" {
		t.Error("launch credential remained available")
	}
}

func TestRejectedListenerRevokesUnusedLaunchToken(t *testing.T) {
	app := newListenerTestApplication(
		t,
		"127.0.0.1:12345",
	)

	if !errors.Is(app.Serve(nil), errInvalidListener) {
		t.Fatal("Serve did not reject nil listener")
	}

	target, err := app.LaunchURL(
		"127.0.0.1:12345",
	)

	if !errors.Is(err, errLaunchUnavailable) ||
		target != "" {
		t.Error("unused launch credential was not revoked")
	}
}
