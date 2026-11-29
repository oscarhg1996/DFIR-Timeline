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

			request.Host = "127.0.0.1:12345"

			New("127.0.0.1:12345").Handler.ServeHTTP(response, request)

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
