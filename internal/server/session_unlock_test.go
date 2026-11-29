package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

func newUnlockTestServer(
	t *testing.T,
	configured bool,
) (http.Handler, *sessionManager, string, *time.Time) {
	t.Helper()

	store, err := profile.NewStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	if configured {
		_, err := store.Create(
			"Tester",
			"One",
			"0042",
		)

		if err != nil {
			t.Fatal(err)
		}
	}

	manager, original, now :=
		newRecoveryTestManager(t)

	server := newProfileSessionServer(
		testProfileHost,
		manager,
		store,
	)

	return server.Handler, manager, original, now
}

func sendUnlockRequest(
	handler http.Handler,
	body string,
) int {
	response := profileTestRequest(
		handler,
		http.MethodPost,
		"/api/session/unlock",
		"",
		body,
		"http://"+testProfileHost,
		"application/json",
	)

	return response.Code
}

func TestUnlockHTTPRecoveryLifecycle(t *testing.T) {
	handler, manager, original, now :=
		newUnlockTestServer(t, true)

	*now = now.Add(sessionIdleTimeout)

	response := profileTestRequest(
		handler,
		http.MethodPost,
		"/api/session/unlock",
		"",
		`{"pin":"0042"}`,
		"http://"+testProfileHost,
		"application/json",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected HTTP 200, received %d",
			response.Code,
		)
	}

	var result launchExchangeResponse

	if err := json.Unmarshal(
		response.Body.Bytes(),
		&result,
	); err != nil {
		t.Fatal(err)
	}

	if result.SessionToken == "" ||
		result.SessionToken == original {
		t.Fatal("fresh session credential not issued")
	}

	if manager.verifySession(original) {
		t.Error("expired credential remains valid")
	}

	if !manager.verifySession(result.SessionToken) {
		t.Error("recovered credential rejected")
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Error("recovery response missing cache protection")
	}

	var fields map[string]json.RawMessage

	if err := json.Unmarshal(
		response.Body.Bytes(),
		&fields,
	); err != nil {
		t.Fatal(err)
	}

	if len(fields) != 1 ||
		fields["session_token"] == nil {
		t.Error("unexpected recovery response fields")
	}

	response = profileTestRequest(
		handler,
		http.MethodGet,
		"/api/session/status",
		original,
		"",
		"",
		"",
	)

	if response.Code != http.StatusUnauthorized {
		t.Error("expired credential authorized")
	}

	response = profileTestRequest(
		handler,
		http.MethodGet,
		"/api/session/status",
		result.SessionToken,
		"",
		"",
		"",
	)

	if response.Code != http.StatusOK {
		t.Error("recovered session not authorized")
	}

	response = profileTestRequest(
		handler,
		http.MethodGet,
		"/api/profile",
		result.SessionToken,
		"",
		"",
		"",
	)

	if response.Code != http.StatusOK {
		t.Error("recovered session cannot access profile")
	}
}

func TestUnlockHTTPIncorrectPINAllowsRetry(t *testing.T) {
	handler, _, _, now :=
		newUnlockTestServer(t, true)

	*now = now.Add(sessionIdleTimeout)

	for _, pin := range []string{
		"1111",
		"2222",
		"3333",
	} {
		body := `{"pin":"` + pin + `"}`

		if status := sendUnlockRequest(handler, body); status != http.StatusUnauthorized {
			t.Errorf(
				"expected HTTP 401, received %d",
				status,
			)
		}
	}

	if status := sendUnlockRequest(
		handler,
		`{"pin":"0042"}`,
	); status != http.StatusOK {
		t.Errorf(
			"immediate retry failed: HTTP %d",
			status,
		)
	}
}

func TestUnlockHTTPRejectsActiveSession(t *testing.T) {
	handler, manager, original, _ :=
		newUnlockTestServer(t, true)

	status := sendUnlockRequest(
		handler,
		`{"pin":"0042"}`,
	)

	if status != http.StatusConflict {
		t.Errorf(
			"expected HTTP 409, received %d",
			status,
		)
	}

	if !manager.verifySession(original) {
		t.Error("original session was invalidated")
	}
}

func TestUnlockHTTPRejectsMissingProfile(t *testing.T) {
	handler, _, _, now :=
		newUnlockTestServer(t, false)

	*now = now.Add(sessionIdleTimeout)

	status := sendUnlockRequest(
		handler,
		`{"pin":"0042"}`,
	)

	if status != http.StatusUnauthorized {
		t.Errorf(
			"expected HTTP 401, received %d",
			status,
		)
	}
}

func TestUnlockHTTPRejectsShutdown(t *testing.T) {
	handler, manager, _, _ :=
		newUnlockTestServer(t, true)

	manager.shutdown()

	status := sendUnlockRequest(
		handler,
		`{"pin":"0042"}`,
	)

	if status != http.StatusConflict {
		t.Errorf(
			"expected HTTP 409, received %d",
			status,
		)
	}
}

func TestUnlockHTTPRejectsInvalidRequests(t *testing.T) {
	handler, _, _, now :=
		newUnlockTestServer(t, true)

	*now = now.Add(sessionIdleTimeout)

	origin := "http://" + testProfileHost

	cases := []struct {
		name        string
		body        string
		origin      string
		contentType string
		status      int
	}{
		{
			"Missing origin",
			`{"pin":"0042"}`,
			"",
			"application/json",
			http.StatusForbidden,
		},
		{
			"Incorrect origin",
			`{"pin":"0042"}`,
			"https://example.invalid",
			"application/json",
			http.StatusForbidden,
		},
		{
			"Missing content type",
			`{"pin":"0042"}`,
			origin,
			"",
			http.StatusUnsupportedMediaType,
		},
		{
			"Incorrect content type",
			`{"pin":"0042"}`,
			origin,
			"text/plain",
			http.StatusUnsupportedMediaType,
		},
		{
			"Malformed JSON",
			"{",
			origin,
			"application/json",
			http.StatusBadRequest,
		},
		{
			"Missing PIN",
			`{}`,
			origin,
			"application/json",
			http.StatusBadRequest,
		},
		{
			"Numeric PIN",
			`{"pin":1234}`,
			origin,
			"application/json",
			http.StatusBadRequest,
		},
		{
			"Short PIN",
			`{"pin":"123"}`,
			origin,
			"application/json",
			http.StatusBadRequest,
		},
		{
			"Long PIN",
			`{"pin":"1234567890123"}`,
			origin,
			"application/json",
			http.StatusBadRequest,
		},
		{
			"Duplicate PIN",
			`{"pin":"0042","pin":"1234"}`,
			origin,
			"application/json",
			http.StatusBadRequest,
		},
		{
			"Case insensitive duplicate",
			`{"pin":"0042","PIN":"1234"}`,
			origin,
			"application/json",
			http.StatusBadRequest,
		},
		{
			"Unknown property",
			`{"pin":"0042","admin":true}`,
			origin,
			"application/json",
			http.StatusBadRequest,
		},
		{
			"Trailing JSON",
			`{"pin":"0042"} {}`,
			origin,
			"application/json",
			http.StatusBadRequest,
		},
		{
			"Oversized request",
			strings.Repeat(
				"x",
				maxProfileRequestSize+1,
			),
			origin,
			"application/json",
			http.StatusRequestEntityTooLarge,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := profileTestRequest(
				handler,
				http.MethodPost,
				"/api/session/unlock",
				"",
				tc.body,
				tc.origin,
				tc.contentType,
			)

			if response.Code != tc.status {
				t.Fatalf(
					"expected HTTP %d, received %d",
					tc.status,
					response.Code,
				)
			}
		})
	}

	// Rejected requests must not create a session
	// or prevent a subsequent legitimate unlock.
	if status := sendUnlockRequest(
		handler,
		`{"pin":"0042"}`,
	); status != http.StatusOK {
		t.Errorf(
			"legitimate recovery failed: HTTP %d",
			status,
		)
	}
}

func TestUnlockHTTPRejectsGET(t *testing.T) {
	handler, _, _, now :=
		newUnlockTestServer(t, true)

	*now = now.Add(sessionIdleTimeout)

	response := profileTestRequest(
		handler,
		http.MethodGet,
		"/api/session/unlock",
		"",
		"",
		"",
		"",
	)

	if response.Code != http.StatusMethodNotAllowed {
		t.Errorf(
			"expected HTTP 405, received %d",
			response.Code,
		)
	}
}
