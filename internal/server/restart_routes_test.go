package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRestartEndpointRejectsUnauthenticated(t *testing.T) {
	manager, err := newSessionManager()
	if err != nil {
		t.Fatal(err)
	}

	defer manager.shutdown()

	coordinator := newRestartCoordinator()
	mux := http.NewServeMux()

	registerRestartRoutes(
		mux,
		manager,
		nil,
		nil,
		coordinator,
		"http://127.0.0.1:12345",
	)

	handler := coordinator.guard(mux)

	for _, token := range []string{"", "invalid-token"} {
		request := httptest.NewRequest(
			"POST",
			"/api/application/restart",
			strings.NewReader(`{"confirm":true}`),
		)

		request.Header.Set(
			"Origin", "http://127.0.0.1:12345",
		)

		request.Header.Set(
			"Content-Type", "application/json",
		)

		if token != "" {
			request.Header.Set(
				"Authorization", "Bearer "+token,
			)
		}

		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		if response.Code != http.StatusUnauthorized {
			t.Fatalf(
				"unexpected status: %d",
				response.Code,
			)
		}

		select {
		case <-coordinator.requestedSignal():
			t.Fatal("unauthenticated restart accepted")
		default:
		}
	}
}

func TestRestartEndpointRejectsGET(t *testing.T) {
	manager, err := newSessionManager()
	if err != nil {
		t.Fatal(err)
	}

	defer manager.shutdown()

	coordinator := newRestartCoordinator()
	mux := http.NewServeMux()

	registerRestartRoutes(
		mux,
		manager,
		nil,
		nil,
		coordinator,
		"http://127.0.0.1:12345",
	)

	response := httptest.NewRecorder()

	coordinator.guard(mux).ServeHTTP(
		response,
		httptest.NewRequest(
			"GET",
			"/api/application/restart",
			nil,
		),
	)

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("unexpected status: %d", response.Code)
	}

	select {
	case <-coordinator.requestedSignal():
		t.Fatal("GET triggered restart")
	default:
	}
}

func newRestartHTTPFixture(
	t *testing.T,
	configuredProfile bool,
) (*storageHTTPFixture, *restartCoordinator) {
	t.Helper()

	f := newStorageHTTPFixture(t, configuredProfile, nil)
	coordinator := newRestartCoordinator()
	mux := http.NewServeMux()

	registerRestartRoutes(
		mux,
		f.manager,
		f.profileStore,
		f.settings,
		coordinator,
		storageTestOrigin,
	)

	f.handler = newHTTPServer(
		storageTestHost,
		coordinator.guard(mux),
	).Handler

	return f, coordinator
}

func assertRestartNotRequested(
	t *testing.T,
	coordinator *restartCoordinator,
) {
	t.Helper()

	select {
	case <-coordinator.requestedSignal():
		t.Fatal("unexpected restart accepted")
	default:
	}
}

func TestRestartEndpointAuthenticatedValidation(t *testing.T) {
	f, coordinator := newRestartHTTPFixture(t, true)

	cases := []struct {
		name   string
		origin string
		body   string
	}{
		{"missing origin", "", `{"confirm":true}`},
		{"foreign origin", "https://example.invalid", `{"confirm":true}`},
		{"null origin", "null", `{"confirm":true}`},
		{"missing confirmation", storageTestOrigin, `{}`},
		{"false confirmation", storageTestOrigin, `{"confirm":false}`},
		{"null confirmation", storageTestOrigin, `{"confirm":null}`},
		{"wrong confirmation type", storageTestOrigin, `{"confirm":"true"}`},
		{"duplicate confirmation", storageTestOrigin, `{"confirm":true,"confirm":true}`},
		{"unexpected command", storageTestOrigin, `{"confirm":true,"command":"test"}`},
		{"unexpected directory", storageTestOrigin, `{"confirm":true,"directory":"test"}`},
		{"malformed JSON", storageTestOrigin, `{"confirm":`},
		{"trailing JSON", storageTestOrigin, `{"confirm":true}{}`},
		{"oversized body", storageTestOrigin, strings.Repeat(" ", 8192)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := f.request(
				"POST",
				"/api/application/restart",
				f.token,
				tc.origin,
				tc.body,
			)

			if response.Code < 400 || response.Code >= 500 {
				t.Fatalf(
					"invalid request not rejected: %d %s",
					response.Code,
					response.Body.String(),
				)
			}

			assertRestartNotRequested(t, coordinator)
		})
	}
}

func TestRestartEndpointRequiresConfiguredProfile(t *testing.T) {
	f, coordinator := newRestartHTTPFixture(t, false)

	response := f.request(
		"POST",
		"/api/application/restart",
		f.token,
		storageTestOrigin,
		`{"confirm":true}`,
	)

	expectStorageHTTPStatus(t, response, http.StatusConflict)
	assertRestartNotRequested(t, coordinator)
}

func TestRestartEndpointRejectsBusyStorage(t *testing.T) {
	f, coordinator := newRestartHTTPFixture(t, true)

	f.settings.selection.mu.Lock()
	f.settings.selection.busy = true
	f.settings.selection.mu.Unlock()

	response := f.request(
		"POST",
		"/api/application/restart",
		f.token,
		storageTestOrigin,
		`{"confirm":true}`,
	)

	expectStorageHTTPStatus(t, response, http.StatusConflict)
	assertRestartNotRequested(t, coordinator)
}

func TestRestartEndpointRejectsConcurrentOperation(t *testing.T) {
	f, coordinator := newRestartHTTPFixture(t, true)

	if !coordinator.beginOperation() {
		t.Fatal("unable to simulate active operation")
	}

	defer coordinator.endOperation()

	response := f.request(
		"POST",
		"/api/application/restart",
		f.token,
		storageTestOrigin,
		`{"confirm":true}`,
	)

	expectStorageHTTPStatus(t, response, http.StatusConflict)
	assertRestartNotRequested(t, coordinator)
}

func TestRestartEndpointAcceptsValidRequest(t *testing.T) {
	f, coordinator := newRestartHTTPFixture(t, true)

	response := f.request(
		"POST",
		"/api/application/restart",
		f.token,
		storageTestOrigin,
		`{"confirm":true}`,
	)

	expectStorageHTTPStatus(t, response, http.StatusAccepted)

	if !strings.Contains(
		response.Body.String(),
		`"restarting"`,
	) {
		t.Fatal("missing restart acknowledgement")
	}

	select {
	case <-coordinator.requestedSignal():
	default:
		t.Fatal("restart signal missing")
	}

	f.settings.selection.mu.Lock()
	closed := f.settings.selection.closed
	f.settings.selection.mu.Unlock()

	if !closed {
		t.Fatal("storage selection remains available")
	}

	response = f.request(
		"POST",
		"/api/application/restart",
		f.token,
		storageTestOrigin,
		`{"confirm":true}`,
	)

	expectStorageHTTPStatus(
		t, response, http.StatusServiceUnavailable,
	)
}
