package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testExchangeOrigin = "http://127.0.0.1:12345"

func TestLaunchExchangeHandler(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		origins        []string
		contentTypes   []string
		expectedStatus int
	}{
		{
			name:           "Valid exchange",
			body:           `{"launch_token":"TOKEN"}`,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "Missing Origin",
			body:           `{"launch_token":"TOKEN"}`,
			origins:        []string{},
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "External Origin",
			body:           `{"launch_token":"TOKEN"}`,
			origins:        []string{"https://attacker.example"},
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Duplicate Origin",
			body:           `{"launch_token":"TOKEN"}`,
			origins:        []string{testExchangeOrigin, testExchangeOrigin},
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Missing content type",
			body:           `{"launch_token":"TOKEN"}`,
			contentTypes:   []string{},
			expectedStatus: http.StatusUnsupportedMediaType,
		},
		{
			name:           "Incorrect content type",
			body:           `{"launch_token":"TOKEN"}`,
			contentTypes:   []string{"text/plain"},
			expectedStatus: http.StatusUnsupportedMediaType,
		},
		{
			name:           "Duplicate content type",
			body:           `{"launch_token":"TOKEN"}`,
			contentTypes:   []string{"application/json", "application/json"},
			expectedStatus: http.StatusUnsupportedMediaType,
		},
		{
			name:           "JSON with charset",
			body:           `{"launch_token":"TOKEN"}`,
			contentTypes:   []string{"application/json; charset=utf-8"},
			expectedStatus: http.StatusOK,
		},
		{
			name:           "Empty body",
			body:           "",
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Malformed JSON",
			body:           `{"launch_token":`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Missing token field",
			body:           `{}`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Duplicate token field",
			body:           `{"launch_token":"TOKEN","launch_token":"TOKEN"}`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Incorrect field capitalization",
			body:           `{"Launch_Token":"TOKEN"}`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Unknown field",
			body:           `{"launch_token":"TOKEN","extra":true}`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Null token",
			body:           `{"launch_token":null}`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Numeric token",
			body:           `{"launch_token":123}`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Nested object",
			body:           `{"launch_token":{"value":"TOKEN"}}`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Array body",
			body:           `[]`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Null body",
			body:           `null`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Trailing JSON",
			body:           `{"launch_token":"TOKEN"} {}`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Trailing invalid content",
			body:           `{"launch_token":"TOKEN"} invalid`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Incorrect launch token",
			body:           `{"launch_token":"invalid"}`,
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "Empty launch token",
			body:           `{"launch_token":""}`,
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "Oversized body",
			body:           strings.Repeat("A", maxExchangeBodySize+1),
			expectedStatus: http.StatusRequestEntityTooLarge,
		},
		{
			name: "Valid JSON with oversized trailing whitespace",
			body: `{"launch_token":"TOKEN"}` +
				strings.Repeat(" ", maxExchangeBodySize),
			expectedStatus: http.StatusRequestEntityTooLarge,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			manager, _ := newTestSessionManager(t)

			launchToken := manager.launchToken

			body := strings.ReplaceAll(
				tc.body, "TOKEN", launchToken,
			)

			request := httptest.NewRequest(
				http.MethodPost,
				"/api/session/exchange",
				strings.NewReader(body),
			)

			origins := tc.origins
			if origins == nil {
				origins = []string{testExchangeOrigin}
			}

			for _, origin := range origins {
				request.Header.Add("Origin", origin)
			}

			contentTypes := tc.contentTypes
			if contentTypes == nil {
				contentTypes = []string{"application/json"}
			}

			for _, contentType := range contentTypes {
				request.Header.Add("Content-Type", contentType)
			}

			response := httptest.NewRecorder()

			handler := launchExchangeHandler(
				manager, testExchangeOrigin,
			)

			handler.ServeHTTP(response, request)

			if response.Code != tc.expectedStatus {
				t.Fatalf(
					"status = %d; expected %d",
					response.Code,
					tc.expectedStatus,
				)
			}

			if tc.expectedStatus == http.StatusOK {
				var result launchExchangeResponse

				err := json.Unmarshal(
					response.Body.Bytes(),
					&result,
				)

				if err != nil {
					t.Fatal("invalid exchange response")
				}

				if !manager.validateSession(result.SessionToken) {
					t.Error("returned session credential is invalid")
				}

				if tokensMatch(launchToken, result.SessionToken) {
					t.Error("launch credential reused as session credential")
				}

				if manager.launchToken != "" {
					t.Error("launch credential was not consumed")
				}

				if response.Result().Header.Get("Cache-Control") != "no-store" {
					t.Error("credential response is not marked no-store")
				}

				if response.Result().Header.Get("Content-Type") != "application/json" {
					t.Error("incorrect response content type")
				}
			} else {
				if manager.sessionToken != "" {
					t.Error("rejected request established a session")
				}

				if manager.launchToken != launchToken {
					t.Error("rejected request consumed the launch token")
				}

				if strings.Contains(response.Body.String(), launchToken) {
					t.Error("error response disclosed launch credential")
				}
			}
		})
	}
}

func newExchangeRequest(token string) *http.Request {
	body, _ := json.Marshal(map[string]string{
		"launch_token": token,
	})

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/session/exchange",
		strings.NewReader(string(body)),
	)

	request.Header.Set("Origin", testExchangeOrigin)
	request.Header.Set("Content-Type", "application/json")

	return request
}

func TestHTTPLaunchTokenReplay(t *testing.T) {
	manager, _ := newTestSessionManager(t)

	launchToken := manager.launchToken

	handler := launchExchangeHandler(
		manager, testExchangeOrigin,
	)

	first := httptest.NewRecorder()

	handler.ServeHTTP(
		first, newExchangeRequest(launchToken),
	)

	if first.Code != http.StatusOK {
		t.Fatal("initial exchange failed")
	}

	var result launchExchangeResponse

	if err := json.Unmarshal(first.Body.Bytes(), &result); err != nil {
		t.Fatal("invalid initial response")
	}

	second := httptest.NewRecorder()

	handler.ServeHTTP(
		second, newExchangeRequest(launchToken),
	)

	if second.Code != http.StatusUnauthorized {
		t.Error("replayed launch token was not rejected")
	}

	if !manager.validateSession(result.SessionToken) {
		t.Error("replay attempt invalidated legitimate session")
	}
}

func TestHTTPExpiredLaunchToken(t *testing.T) {
	manager, now := newTestSessionManager(t)

	launchToken := manager.launchToken

	*now = now.Add(launchTokenLifetime)

	response := httptest.NewRecorder()

	handler := launchExchangeHandler(
		manager, testExchangeOrigin,
	)

	handler.ServeHTTP(
		response, newExchangeRequest(launchToken),
	)

	if response.Code != http.StatusUnauthorized {
		t.Error("expired launch token was accepted")
	}

	if manager.sessionToken != "" {
		t.Error("expired launch token established a session")
	}
}

type failingResponseWriter struct {
	*httptest.ResponseRecorder
}

func (w *failingResponseWriter) Write(
	body []byte,
) (int, error) {
	return 0, errors.New("simulated response write failure")
}

func TestExchangeResponseWriteFailure(t *testing.T) {
	manager, _ := newTestSessionManager(t)

	launchToken := manager.launchToken

	response := &failingResponseWriter{
		ResponseRecorder: httptest.NewRecorder(),
	}

	handler := launchExchangeHandler(
		manager, testExchangeOrigin,
	)

	handler.ServeHTTP(
		response, newExchangeRequest(launchToken),
	)

	if manager.sessionToken != "" {
		t.Error("session remained active after response write failure")
	}

	if manager.launchToken != "" {
		t.Error("launch token remained available after response write failure")
	}
}

func TestSessionStatusHandler(t *testing.T) {
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/session/status",
		nil,
	)

	response := httptest.NewRecorder()

	sessionStatusHandler(response, request)

	if response.Code != http.StatusOK {
		t.Error("unexpected session status response")
	}

	if response.Body.String() != `{"authenticated":true}` {
		t.Error("unexpected session status response body")
	}

	if response.Result().Header.Get("Content-Type") != "application/json" {
		t.Error("incorrect session status content type")
	}
}

func TestSessionStatusResponseWriteFailure(t *testing.T) {
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/session/status",
		nil,
	)

	response := &failingResponseWriter{
		ResponseRecorder: httptest.NewRecorder(),
	}

	sessionStatusHandler(response, request)
}
