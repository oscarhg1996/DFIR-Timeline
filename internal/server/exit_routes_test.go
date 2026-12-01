package server

import (
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestExitEndpointAuthorization(t *testing.T) {
	f, coordinator := newRestartHTTPFixture(t, true)

	for _, token := range []string{"", "invalid-token"} {
		response := f.request(
			"POST",
			"/api/application/exit",
			token,
			storageTestOrigin,
			`{"confirm":true}`,
		)

		expectStorageHTTPStatus(
			t, response, http.StatusUnauthorized,
		)

		assertRestartNotRequested(t, coordinator)
	}
}

func TestExitEndpointRejectsGET(t *testing.T) {
	f, coordinator := newRestartHTTPFixture(t, true)

	response := f.request(
		"GET",
		"/api/application/exit",
		f.token,
		storageTestOrigin,
		"",
	)

	expectStorageHTTPStatus(
		t, response, http.StatusMethodNotAllowed,
	)

	assertRestartNotRequested(t, coordinator)
}

func TestExitEndpointValidation(t *testing.T) {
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
		{"wrong type", storageTestOrigin, `{"confirm":"true"}`},
		{"duplicate field", storageTestOrigin, `{"confirm":true,"confirm":true}`},
		{"unexpected field", storageTestOrigin, `{"confirm":true,"command":"test"}`},
		{"malformed JSON", storageTestOrigin, `{"confirm":`},
		{"trailing JSON", storageTestOrigin, `{"confirm":true}{}`},
		{"oversized request", storageTestOrigin, strings.Repeat(" ", 8192)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := f.request(
				"POST",
				"/api/application/exit",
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

func TestExitEndpointRequiresProfile(t *testing.T) {
	f, coordinator := newRestartHTTPFixture(t, false)

	response := f.request(
		"POST",
		"/api/application/exit",
		f.token,
		storageTestOrigin,
		`{"confirm":true}`,
	)

	expectStorageHTTPStatus(t, response, http.StatusConflict)
	assertRestartNotRequested(t, coordinator)
}

func TestExitEndpointRejectsBusyStorage(t *testing.T) {
	f, coordinator := newRestartHTTPFixture(t, true)

	f.settings.selection.mu.Lock()
	f.settings.selection.busy = true
	f.settings.selection.mu.Unlock()

	response := f.request(
		"POST",
		"/api/application/exit",
		f.token,
		storageTestOrigin,
		`{"confirm":true}`,
	)

	expectStorageHTTPStatus(t, response, http.StatusConflict)
	assertRestartNotRequested(t, coordinator)
}

func TestExitEndpointRejectsActiveOperation(t *testing.T) {
	f, coordinator := newRestartHTTPFixture(t, true)

	if !coordinator.beginOperation() {
		t.Fatal("unable to simulate active request")
	}

	defer coordinator.endOperation()

	response := f.request(
		"POST",
		"/api/application/exit",
		f.token,
		storageTestOrigin,
		`{"confirm":true}`,
	)

	expectStorageHTTPStatus(t, response, http.StatusConflict)
	assertRestartNotRequested(t, coordinator)
}

func TestExitEndpointAcceptsValidRequest(t *testing.T) {
	f, coordinator := newRestartHTTPFixture(t, true)

	response := f.request(
		"POST",
		"/api/application/exit",
		f.token,
		storageTestOrigin,
		`{"confirm":true}`,
	)

	expectStorageHTTPStatus(t, response, http.StatusAccepted)

	if !strings.Contains(response.Body.String(), `"exiting"`) {
		t.Fatal("missing exit acknowledgement")
	}

	select {
	case <-coordinator.requestedSignal():
	default:
		t.Fatal("exit signal missing")
	}

	if !coordinator.isExitRequested() {
		t.Fatal("exit incorrectly classified as restart")
	}

	f.settings.selection.mu.Lock()
	closed := f.settings.selection.closed
	f.settings.selection.mu.Unlock()

	if !closed {
		t.Fatal("storage selection remains available")
	}

	for _, path := range []string{
		"/api/application/exit",
		"/api/application/restart",
	} {
		response = f.request(
			"POST",
			path,
			f.token,
			storageTestOrigin,
			`{"confirm":true}`,
		)

		expectStorageHTTPStatus(
			t, response, http.StatusServiceUnavailable,
		)
	}
}

func TestExitCoordinatorRestartExclusion(t *testing.T) {
	for _, exit := range []bool{false, true} {
		coordinator := newRestartCoordinator()

		if coordinator.requestExit() {
			t.Fatal("exit accepted without active request")
		}

		if !coordinator.beginOperation() {
			t.Fatal("initial operation rejected")
		}

		var accepted bool

		if exit {
			accepted = coordinator.requestExit()
		} else {
			accepted = coordinator.requestRestart()
		}

		if !accepted {
			t.Fatal("initial lifecycle operation rejected")
		}

		if coordinator.isExitRequested() != exit {
			t.Fatal("incorrect lifecycle state")
		}

		if coordinator.requestExit() ||
			coordinator.requestRestart() {
			t.Fatal("second lifecycle request accepted")
		}

		coordinator.endOperation()

		if coordinator.beginOperation() {
			t.Fatal("new operation accepted after shutdown request")
		}
	}
}

func TestExitCoordinatorConcurrentLifecycleRequests(t *testing.T) {
	coordinator := newRestartCoordinator()

	if !coordinator.beginOperation() {
		t.Fatal("initial operation rejected")
	}

	defer coordinator.endOperation()

	var accepted atomic.Int32
	var workers sync.WaitGroup

	for i := 0; i < 20; i++ {
		workers.Add(1)

		go func(exit bool) {
			defer workers.Done()

			var ok bool

			if exit {
				ok = coordinator.requestExit()
			} else {
				ok = coordinator.requestRestart()
			}

			if ok {
				accepted.Add(1)
			}
		}(i%2 == 0)
	}

	workers.Wait()

	if accepted.Load() != 1 {
		t.Fatal("multiple lifecycle requests accepted")
	}
}
