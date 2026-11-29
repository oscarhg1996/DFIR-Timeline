package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHostValidation(t *testing.T) {
	const expectedHost = "127.0.0.1:12345"

	tests := []struct {
		name           string
		host           string
		expectedStatus int
	}{
		{
			name:           "Valid host",
			host:           "127.0.0.1:12345",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "Unexpected domain",
			host:           "attacker.example:12345",
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Incorrect port",
			host:           "127.0.0.1:9999",
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Missing port",
			host:           "127.0.0.1",
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Localhost alias",
			host:           "localhost:12345",
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Empty host",
			host:           "",
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Deceptive hostname",
			host:           "127.0.0.1.attacker.example:12345",
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "IPv6 loopback",
			host:           "[::1]:12345",
			expectedStatus: http.StatusForbidden,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(
				http.MethodGet,
				"/health",
				nil,
			)

			request.Host = tc.host

			response := httptest.NewRecorder()

			newTestHTTPServer(t, expectedHost).Handler.ServeHTTP(response, request)

			if response.Code != tc.expectedStatus {
				t.Errorf(
					"Host %q: got %d, expected %d",
					tc.host,
					response.Code,
					tc.expectedStatus,
				)
			}
		})
	}
}

func TestRejectedHostDoesNotReachHandler(t *testing.T) {
	handlerCalled := false

	next := http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			w.WriteHeader(http.StatusOK)
		},
	)

	handler := validateHost("127.0.0.1:12345", next)

	request := httptest.NewRequest(
		http.MethodGet,
		"/health",
		nil,
	)

	request.Host = "attacker.example:12345"

	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if handlerCalled {
		t.Error("rejected request reached the application handler")
	}

	if response.Code != http.StatusForbidden {
		t.Errorf("unexpected status: %d", response.Code)
	}
}

// validateOrigin rejects requests containing an unexpected Origin header.
func TestOriginValidation(t *testing.T) {
	const expectedHost = "127.0.0.1:12345"
	const expectedOrigin = "http://127.0.0.1:12345"

	tests := []struct {
		name           string
		origins        []string
		expectedStatus int
	}{
		{
			name:           "No Origin header",
			origins:        nil,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "Valid origin",
			origins:        []string{expectedOrigin},
			expectedStatus: http.StatusOK,
		},
		{
			name:           "External origin",
			origins:        []string{"https://attacker.example"},
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Incorrect port",
			origins:        []string{"http://127.0.0.1:9999"},
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Localhost alias",
			origins:        []string{"http://localhost:12345"},
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Null origin",
			origins:        []string{"null"},
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Incorrect scheme",
			origins:        []string{"https://127.0.0.1:12345"},
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Empty origin",
			origins:        []string{""},
			expectedStatus: http.StatusForbidden,
		},
		{
			name: "Duplicate origins",
			origins: []string{
				expectedOrigin,
				expectedOrigin,
			},
			expectedStatus: http.StatusForbidden,
		},
		{
			name: "Mixed origins",
			origins: []string{
				expectedOrigin,
				"https://attacker.example",
			},
			expectedStatus: http.StatusForbidden,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(
				http.MethodGet,
				"/health",
				nil,
			)

			request.Host = expectedHost

			for _, origin := range tc.origins {
				request.Header.Add("Origin", origin)
			}

			response := httptest.NewRecorder()

			newTestHTTPServer(t, expectedHost).Handler.ServeHTTP(
				response,
				request,
			)

			if response.Code != tc.expectedStatus {
				t.Errorf(
					"Origins %q: got %d, expected %d",
					tc.origins,
					response.Code,
					tc.expectedStatus,
				)
			}
		})
	}
}

func TestRejectedOriginDoesNotReachHandler(t *testing.T) {
	handlerCalled := false

	next := http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			w.WriteHeader(http.StatusOK)
		},
	)

	handler := validateOrigin(
		"http://127.0.0.1:12345",
		next,
	)

	request := httptest.NewRequest(
		http.MethodGet,
		"/health",
		nil,
	)

	request.Header.Set("Origin", "https://attacker.example")

	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if handlerCalled {
		t.Error("rejected origin reached application handler")
	}

	if response.Code != http.StatusForbidden {
		t.Errorf("unexpected status: %d", response.Code)
	}
}
