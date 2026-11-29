package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSecurityHeaders(t *testing.T) {
	const expectedHost = "127.0.0.1:12345"

	expectedHeaders := map[string]string{
		"X-Frame-Options":              "DENY",
		"X-Content-Type-Options":       "nosniff",
		"Referrer-Policy":              "no-referrer",
		"Cache-Control":                "no-store",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Permissions-Policy": "camera=(), microphone=(), " +
			"geolocation=(), payment=(), usb=()",
		"Content-Security-Policy": "default-src 'none'; " +
			"script-src 'self'; " +
			"style-src 'self'; " +
			"img-src 'self'; " +
			"font-src 'self'; " +
			"connect-src 'self'; " +
			"object-src 'none'; " +
			"base-uri 'none'; " +
			"frame-ancestors 'none'; " +
			"form-action 'self'",
	}

	tests := []struct {
		name           string
		method         string
		path           string
		host           string
		origin         string
		expectedStatus int
	}{
		{
			name:           "Successful response",
			method:         http.MethodGet,
			path:           "/health",
			host:           expectedHost,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "Unknown endpoint",
			method:         http.MethodGet,
			path:           "/nonexistent",
			host:           expectedHost,
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "Rejected method",
			method:         http.MethodPost,
			path:           "/health",
			host:           expectedHost,
			expectedStatus: http.StatusMethodNotAllowed,
		},
		{
			name:           "Rejected host",
			method:         http.MethodGet,
			path:           "/health",
			host:           "attacker.example:12345",
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Rejected origin",
			method:         http.MethodGet,
			path:           "/health",
			host:           expectedHost,
			origin:         "https://attacker.example",
			expectedStatus: http.StatusForbidden,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(
				tc.method,
				tc.path,
				nil,
			)

			request.Host = tc.host

			if tc.origin != "" {
				request.Header.Set("Origin", tc.origin)
			}

			response := httptest.NewRecorder()

			newTestHTTPServer(t, expectedHost).Handler.ServeHTTP(
				response,
				request,
			)

			if response.Code != tc.expectedStatus {
				t.Errorf(
					"status = %d; expected %d",
					response.Code,
					tc.expectedStatus,
				)
			}

			for name, expected := range expectedHeaders {
				actual := response.Result().Header.Get(name)

				if actual != expected {
					t.Errorf(
						"header %s = %q; expected %q",
						name,
						actual,
						expected,
					)
				}
			}
		})
	}
}
