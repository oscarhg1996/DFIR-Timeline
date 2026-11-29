package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPPassiveStatusDoesNotExtendSession(t *testing.T) {
	manager, token, now := newActivityTestSession(t)

	const host = "127.0.0.1:12345"

	server := newSessionServer(host, manager)

	originalActivity := manager.sessionLastUsed

	requestStatus := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(
			http.MethodGet,
			"http://"+host+"/api/session/status",
			nil,
		)

		req.Header.Set(
			"Authorization",
			"Bearer "+token,
		)

		response := httptest.NewRecorder()

		server.Handler.ServeHTTP(response, req)

		return response
	}

	for minute := 1; minute < 60; minute++ {
		*now = originalActivity.Add(
			time.Duration(minute) * time.Minute,
		)

		response := requestStatus()

		if response.Code != http.StatusOK {
			t.Fatalf(
				"passive status request failed at minute %d: %d",
				minute,
				response.Code,
			)
		}

		if !manager.sessionLastUsed.Equal(originalActivity) {
			t.Fatal("HTTP status request extended session activity")
		}

		if response.Header().Get("Cache-Control") != "no-store" {
			t.Error("status response missing cache protection")
		}
	}

	*now = originalActivity.Add(sessionIdleTimeout)

	response := requestStatus()

	if response.Code != http.StatusUnauthorized {
		t.Error("expired HTTP session was accepted")
	}

	if response.Header().Get("WWW-Authenticate") !=
		`Bearer realm="DFIR-Timeline"` {
		t.Error("expired session missing authentication challenge")
	}

	if manager.sessionToken != "" {
		t.Error("expired credential remained in session manager")
	}
}

func TestHTTPActiveAuthorizationRecordsActivity(t *testing.T) {
	manager, token, now := newActivityTestSession(t)

	originalActivity := manager.sessionLastUsed

	*now = originalActivity.Add(30 * time.Minute)

	called := false

	handler := requireSession(
		manager,
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				called = true
				w.WriteHeader(http.StatusOK)
			},
		),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"http://127.0.0.1:12345/test",
		nil,
	)

	req.Header.Set(
		"Authorization",
		"Bearer "+token,
	)

	response := httptest.NewRecorder()

	handler.ServeHTTP(response, req)

	if response.Code != http.StatusOK || !called {
		t.Fatal("authorized activity was rejected")
	}

	if !manager.sessionLastUsed.Equal(*now) {
		t.Error("authorized HTTP activity did not update timestamp")
	}
}

func TestHTTPPassiveAuthorizationRejectsRevokedSession(t *testing.T) {
	manager, token, _ := newActivityTestSession(t)

	const host = "127.0.0.1:12345"

	server := newSessionServer(host, manager)

	manager.revokeSession()

	req := httptest.NewRequest(
		http.MethodGet,
		"http://"+host+"/api/session/status",
		nil,
	)

	req.Header.Set(
		"Authorization",
		"Bearer "+token,
	)

	response := httptest.NewRecorder()

	server.Handler.ServeHTTP(response, req)

	if response.Code != http.StatusUnauthorized {
		t.Error("revoked session remained authorized")
	}
}
