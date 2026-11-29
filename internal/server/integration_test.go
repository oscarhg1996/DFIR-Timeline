package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// startIntegrationServer starts the session-enabled
// application server on an actual loopback connection.
func startIntegrationServer(
	t *testing.T,
) (string, *sessionManager, *http.Client) {
	t.Helper()

	listener, err := NewListener()
	if err != nil {
		t.Fatal("listener initialization failed")
	}

	manager, err := newSessionManager()
	if err != nil {
		listener.Close()
		t.Fatal("session manager initialization failed")
	}

	host := listener.Addr().String()
	baseURL := "http://" + host

	server := newSessionServer(host, manager)

	serverErrors := make(chan error, 1)

	go func() {
		serverErrors <- server.Serve(listener)
	}()

	transport := &http.Transport{
		Proxy: nil,
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   5 * time.Second,
		CheckRedirect: func(
			req *http.Request,
			via []*http.Request,
		) error {
			return http.ErrUseLastResponse
		},
	}

	t.Cleanup(func() {
		transport.CloseIdleConnections()

		ctx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		if err := server.Shutdown(ctx); err != nil {
			server.Close()
			t.Error("integration server shutdown failed")
		}

		manager.revokeSession()

		select {
		case err := <-serverErrors:
			if !errors.Is(err, http.ErrServerClosed) {
				t.Error("unexpected server termination")
			}

		case <-time.After(5 * time.Second):
			t.Error("server did not terminate")
		}
	})

	return baseURL, manager, client
}

func TestSessionHTTPIntegration(t *testing.T) {
	baseURL, manager, client := startIntegrationServer(t)

	launchToken := manager.launchToken

	sessionToken := ""

	tests := []struct {
		name           string
		method         string
		path           string
		credential     string
		exchange       bool
		origin         string
		host           string
		expectedStatus int
	}{
		{
			name:           "Public health endpoint",
			method:         http.MethodGet,
			path:           "/health",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "Unauthorized session status",
			method:         http.MethodGet,
			path:           "/api/session/status",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "Launch credential cannot authorize status",
			method:         http.MethodGet,
			path:           "/api/session/status",
			credential:     "launch",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "Incorrect exchange method",
			method:         http.MethodGet,
			path:           "/api/session/exchange",
			expectedStatus: http.StatusMethodNotAllowed,
		},
		{
			name:           "Exchange without Origin",
			method:         http.MethodPost,
			path:           "/api/session/exchange",
			exchange:       true,
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Exchange with invalid Host",
			method:         http.MethodPost,
			path:           "/api/session/exchange",
			exchange:       true,
			origin:         baseURL,
			host:           "attacker.example",
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Exchange with external Origin",
			method:         http.MethodPost,
			path:           "/api/session/exchange",
			exchange:       true,
			origin:         "https://attacker.example",
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Valid launch exchange",
			method:         http.MethodPost,
			path:           "/api/session/exchange",
			exchange:       true,
			origin:         baseURL,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "Authorized session status",
			method:         http.MethodGet,
			path:           "/api/session/status",
			credential:     "session",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "Authorized credential with invalid Host",
			method:         http.MethodGet,
			path:           "/api/session/status",
			credential:     "session",
			host:           "attacker.example",
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Authorized credential with invalid Origin",
			method:         http.MethodGet,
			path:           "/api/session/status",
			credential:     "session",
			origin:         "https://attacker.example",
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Launch token replay",
			method:         http.MethodPost,
			path:           "/api/session/exchange",
			exchange:       true,
			origin:         baseURL,
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "Session remains valid after replay",
			method:         http.MethodGet,
			path:           "/api/session/status",
			credential:     "session",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "Incorrect status method",
			method:         http.MethodPost,
			path:           "/api/session/status",
			credential:     "session",
			expectedStatus: http.StatusMethodNotAllowed,
		},
	}

	for _, tc := range tests {
		passed := t.Run(tc.name, func(t *testing.T) {
			var body io.Reader

			if tc.exchange {
				payload, err := json.Marshal(
					map[string]string{
						"launch_token": launchToken,
					},
				)

				if err != nil {
					t.Fatal("request encoding failed")
				}

				body = strings.NewReader(string(payload))
			}

			request, err := http.NewRequest(
				tc.method,
				baseURL+tc.path,
				body,
			)

			if err != nil {
				t.Fatal("request creation failed")
			}

			if tc.exchange {
				request.Header.Set(
					"Content-Type",
					"application/json",
				)
			}

			if tc.origin != "" {
				request.Header.Set("Origin", tc.origin)
			}

			if tc.host != "" {
				request.Host = tc.host
			}

			switch tc.credential {
			case "launch":
				request.Header.Set(
					"Authorization",
					"Bearer "+launchToken,
				)

			case "session":
				if sessionToken == "" {
					t.Fatal("session was not initialized")
				}

				request.Header.Set(
					"Authorization",
					"Bearer "+sessionToken,
				)
			}

			response, err := client.Do(request)
			if err != nil {
				t.Fatal("HTTP request failed")
			}

			defer response.Body.Close()

			responseBody, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal("response read failed")
			}

			if response.StatusCode != tc.expectedStatus {
				t.Fatalf(
					"status = %d; expected %d",
					response.StatusCode,
					tc.expectedStatus,
				)
			}

			if response.Header.Get("Cache-Control") != "no-store" {
				t.Error("missing cache protection")
			}

			if response.Header.Get("Content-Security-Policy") == "" {
				t.Error("missing Content Security Policy")
			}

			if response.Header.Get("Access-Control-Allow-Origin") != "" {
				t.Error("unexpected cross-origin access permission")
			}

			if tc.exchange &&
				tc.expectedStatus == http.StatusOK {
				var result launchExchangeResponse

				if err := json.Unmarshal(
					responseBody,
					&result,
				); err != nil {
					t.Fatal("invalid exchange response")
				}

				if len(result.SessionToken) != encodedTokenLength {
					t.Fatal("invalid session credential")
				}

				if tokensMatch(launchToken, result.SessionToken) {
					t.Fatal("launch credential reused as session credential")
				}

				sessionToken = result.SessionToken
			}

			if tc.path == "/api/session/status" &&
				tc.expectedStatus == http.StatusOK {
				if string(responseBody) != `{"authenticated":true}` {
					t.Error("unexpected authenticated response")
				}
			}

			if tc.expectedStatus != http.StatusOK {
				if strings.Contains(
					string(responseBody),
					launchToken,
				) {
					t.Error("response disclosed launch credential")
				}

				if sessionToken != "" &&
					strings.Contains(
						string(responseBody),
						sessionToken,
					) {
					t.Error("response disclosed session credential")
				}
			}
		})

		if !passed {
			t.Fatal("integration workflow failed")
		}
	}
}
