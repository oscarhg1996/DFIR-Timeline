package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtractBearerToken(t *testing.T) {
	token := strings.Repeat("A", 43)

	tests := []struct {
		name    string
		headers []string
		valid   bool
	}{
		{
			name:    "Valid Bearer token",
			headers: []string{"Bearer " + token},
			valid:   true,
		},
		{
			name:    "Lowercase Bearer scheme",
			headers: []string{"bearer " + token},
			valid:   true,
		},
		{
			name: "Missing header",
		},
		{
			name:    "Empty header",
			headers: []string{""},
		},
		{
			name:    "Incorrect scheme",
			headers: []string{"Basic " + token},
		},
		{
			name:    "Missing credential",
			headers: []string{"Bearer"},
		},
		{
			name:    "Empty credential",
			headers: []string{"Bearer "},
		},
		{
			name:    "Truncated token",
			headers: []string{"Bearer " + token[:42]},
		},
		{
			name:    "Oversized token",
			headers: []string{"Bearer " + token + "A"},
		},
		{
			name:    "Invalid character",
			headers: []string{"Bearer " + token[:42] + "!"},
		},
		{
			name:    "Embedded whitespace",
			headers: []string{"Bearer " + token[:21] + " " + token[22:]},
		},
		{
			name:    "Extra separator",
			headers: []string{"Bearer  " + token},
		},
		{
			name:    "Duplicate headers",
			headers: []string{"Bearer " + token, "Bearer " + token},
		},
		{
			name:    "Combined credentials",
			headers: []string{"Bearer " + token + ", Bearer " + token},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)

			for _, header := range tc.headers {
				request.Header.Add("Authorization", header)
			}

			extracted, valid := extractBearerToken(request)

			if valid != tc.valid {
				t.Errorf("valid = %t; expected %t", valid, tc.valid)
			}

			if tc.valid && extracted != token {
				t.Error("incorrect credential extracted")
			}

			if !tc.valid && extracted != "" {
				t.Error("invalid credential was returned")
			}
		})
	}
}

func TestRequireSession(t *testing.T) {
	tests := []struct {
		name           string
		credential     string
		expectedStatus int
	}{
		{
			name:           "Valid session",
			credential:     "valid",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "Missing credential",
			credential:     "missing",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "Incorrect credential",
			credential:     "incorrect",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "Launch token",
			credential:     "launch",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "Expired session",
			credential:     "expired",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "Revoked session",
			credential:     "revoked",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "Duplicate credentials",
			credential:     "duplicate",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "Malformed credential",
			credential:     "malformed",
			expectedStatus: http.StatusUnauthorized,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			manager, now := newTestSessionManager(t)

			launchToken := manager.launchToken

			sessionToken, err := manager.exchangeLaunchToken(launchToken)
			if err != nil {
				t.Fatal("session initialization failed")
			}

			request := httptest.NewRequest(http.MethodGet, "/protected", nil)

			switch tc.credential {
			case "valid":
				request.Header.Set("Authorization", "Bearer "+sessionToken)

			case "missing":
			// Intentionally omit the authorization header.

			case "incorrect":
				invalidToken, err := generateToken()
				if err != nil {
					t.Fatal("token generation failed")
				}
				request.Header.Set("Authorization", "Bearer "+invalidToken)

			case "launch":
				request.Header.Set("Authorization", "Bearer "+launchToken)

			case "expired":
				*now = now.Add(sessionIdleTimeout)
				request.Header.Set("Authorization", "Bearer "+sessionToken)

			case "revoked":
				manager.revokeSession()
				request.Header.Set("Authorization", "Bearer "+sessionToken)

			case "duplicate":
				request.Header.Add("Authorization", "Bearer "+sessionToken)
				request.Header.Add("Authorization", "Bearer "+sessionToken)

			case "malformed":
				request.Header.Set("Authorization", "Bearer invalid")

			default:
				t.Fatal("unknown test scenario")
			}

			handlerCalled := false

			next := http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					handlerCalled = true
					w.WriteHeader(http.StatusOK)
				},
			)

			handler := requireSession(manager, next)
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if response.Code != tc.expectedStatus {
				t.Errorf(
					"status = %d; expected %d",
					response.Code,
					tc.expectedStatus,
				)
			}

			shouldReachHandler := tc.expectedStatus == http.StatusOK

			if handlerCalled != shouldReachHandler {
				t.Error("unexpected protected handler execution")
			}

			if tc.expectedStatus == http.StatusUnauthorized {
				challenge := response.Result().Header.Get("WWW-Authenticate")

				if challenge != `Bearer realm="DFIR-Timeline"` {
					t.Error("missing or incorrect authentication challenge")
				}

				if response.Body.String() != "Unauthorized\n" {
					t.Error("unexpected unauthorized response body")
				}
			}
		})
	}
}
