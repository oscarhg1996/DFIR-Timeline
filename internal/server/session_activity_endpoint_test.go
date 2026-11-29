package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSessionActivityEndpoint(t *testing.T) {
	const host = "127.0.0.1:12345"
	const origin = "http://" + host

	cases := []struct {
		name            string
		method          string
		origins         []string
		credential      string
		body            string
		elapsed         time.Duration
		revoke          bool
		expectedCode    int
		recordsActivity bool
	}{
		{
			name:            "Valid activity",
			method:          http.MethodPost,
			origins:         []string{origin},
			credential:      "valid",
			elapsed:         30 * time.Minute,
			expectedCode:    http.StatusNoContent,
			recordsActivity: true,
		},
		{
			name:         "Missing origin",
			method:       http.MethodPost,
			credential:   "valid",
			expectedCode: http.StatusForbidden,
		},
		{
			name:         "Incorrect origin",
			method:       http.MethodPost,
			origins:      []string{"https://example.invalid"},
			credential:   "valid",
			expectedCode: http.StatusForbidden,
		},
		{
			name:         "Duplicate origin",
			method:       http.MethodPost,
			origins:      []string{origin, origin},
			credential:   "valid",
			expectedCode: http.StatusForbidden,
		},
		{
			name:         "Missing credential",
			method:       http.MethodPost,
			origins:      []string{origin},
			expectedCode: http.StatusUnauthorized,
		},
		{
			name:         "Invalid credential",
			method:       http.MethodPost,
			origins:      []string{origin},
			credential:   "invalid",
			expectedCode: http.StatusUnauthorized,
		},
		{
			name:         "Malformed credential",
			method:       http.MethodPost,
			origins:      []string{origin},
			credential:   "malformed",
			expectedCode: http.StatusUnauthorized,
		},
		{
			name:         "Unexpected request body",
			method:       http.MethodPost,
			origins:      []string{origin},
			credential:   "valid",
			body:         "x",
			expectedCode: http.StatusBadRequest,
		},
		{
			name:         "Oversized request body",
			method:       http.MethodPost,
			origins:      []string{origin},
			credential:   "valid",
			body:         strings.Repeat("x", 2048),
			expectedCode: http.StatusRequestEntityTooLarge,
		},
		{
			name:         "Incorrect request method",
			method:       http.MethodGet,
			origins:      []string{origin},
			credential:   "valid",
			expectedCode: http.StatusMethodNotAllowed,
		},
		{
			name:         "Expired session",
			method:       http.MethodPost,
			origins:      []string{origin},
			credential:   "valid",
			elapsed:      sessionIdleTimeout,
			expectedCode: http.StatusUnauthorized,
		},
		{
			name:         "Revoked session",
			method:       http.MethodPost,
			origins:      []string{origin},
			credential:   "valid",
			revoke:       true,
			expectedCode: http.StatusUnauthorized,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manager, token, now :=
				newActivityTestSession(t)

			server := newSessionServer(host, manager)

			if tc.revoke {
				manager.revokeSession()
			}

			originalActivity := manager.sessionLastUsed

			elapsed := tc.elapsed
			if elapsed == 0 {
				elapsed = 15 * time.Minute
			}

			*now = now.Add(elapsed)

			req := httptest.NewRequest(
				tc.method,
				origin+"/api/session/activity",
				strings.NewReader(tc.body),
			)

			for _, value := range tc.origins {
				req.Header.Add("Origin", value)
			}

			switch tc.credential {
			case "valid":
				req.Header.Set(
					"Authorization",
					"Bearer "+token,
				)
			case "invalid":
				invalid := strings.Repeat("A", 43)

				if invalid == token {
					invalid = strings.Repeat("B", 42) + "A"
				}

				req.Header.Set(
					"Authorization",
					"Bearer "+invalid,
				)
			case "malformed":
				req.Header.Set(
					"Authorization",
					"Bearer invalid",
				)
			}

			response := httptest.NewRecorder()

			server.Handler.ServeHTTP(response, req)

			if response.Code != tc.expectedCode {
				t.Fatalf(
					"expected HTTP %d, received %d",
					tc.expectedCode,
					response.Code,
				)
			}

			if tc.recordsActivity {
				if !manager.sessionLastUsed.Equal(*now) {
					t.Error("activity timestamp was not updated")
				}

				if response.Body.Len() != 0 {
					t.Error("activity response must be empty")
				}
			} else if manager.sessionLastUsed.After(
				originalActivity,
			) {
				t.Error("rejected request extended session")
			}

			if response.Header().Get("Cache-Control") !=
				"no-store" {
				t.Error("response missing cache protection")
			}
		})
	}
}

func TestSessionActivityCannotBypassAbsoluteExpiration(
	t *testing.T,
) {
	manager, token, now := newActivityTestSession(t)

	const host = "127.0.0.1:12345"
	const origin = "http://" + host

	server := newSessionServer(host, manager)

	created := manager.sessionCreatedAt

	notify := func() int {
		req := httptest.NewRequest(
			http.MethodPost,
			origin+"/api/session/activity",
			nil,
		)

		req.Header.Set("Origin", origin)
		req.Header.Set("Authorization", "Bearer "+token)

		response := httptest.NewRecorder()

		server.Handler.ServeHTTP(response, req)

		return response.Code
	}

	for minute := 30; minute < 1440; minute += 30 {
		*now = created.Add(
			time.Duration(minute) * time.Minute,
		)

		if notify() != http.StatusNoContent {
			t.Fatal("valid activity rejected prematurely")
		}
	}

	*now = created.Add(sessionMaxLifetime)

	if notify() != http.StatusUnauthorized {
		t.Error("activity bypassed absolute session expiration")
	}

	if manager.sessionToken != "" {
		t.Error("expired credential was not cleared")
	}
}
