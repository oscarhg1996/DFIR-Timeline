package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

const testProfileHost = "127.0.0.1:12345"

const validProfileSetup = `{
    "first_name":"John",
    "last_name":"Smith",
    "pin":"0042",
    "confirm_pin":"0042"
}`

func newProfileTestServer(
	t *testing.T,
) (http.Handler, *profile.Store, string) {
	t.Helper()

	store, err := profile.NewStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	manager, token, _ := newActivityTestSession(t)

	mux := http.NewServeMux()

	registerProfileRoutes(
		mux,
		manager,
		store,
		"http://"+testProfileHost,
	)

	server := newHTTPServer(
		testProfileHost,
		mux,
	)

	return server.Handler, store, token
}

func profileTestRequest(
	handler http.Handler,
	method string,
	path string,
	token string,
	body string,
	origin string,
	contentType string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		method,
		"http://"+testProfileHost+path,
		strings.NewReader(body),
	)

	if token != "" {
		request.Header.Set(
			"Authorization",
			"Bearer "+token,
		)
	}

	if origin != "" {
		request.Header.Set("Origin", origin)
	}

	if contentType != "" {
		request.Header.Set(
			"Content-Type",
			contentType,
		)
	}

	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	return response
}

func TestProfileHTTPSetupLifecycle(t *testing.T) {
	handler, store, token := newProfileTestServer(t)

	response := profileTestRequest(
		handler,
		http.MethodGet,
		"/api/profile",
		token,
		"",
		"",
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatal("profile retrieval failed")
	}

	var initial profileResponse

	if err := json.Unmarshal(
		response.Body.Bytes(),
		&initial,
	); err != nil {
		t.Fatal(err)
	}

	if initial.Configured ||
		initial.Investigator != nil {
		t.Fatal("unexpected existing profile")
	}

	response = profileTestRequest(
		handler,
		http.MethodPost,
		"/api/profile/setup",
		token,
		validProfileSetup,
		"http://"+testProfileHost,
		"application/json",
	)

	if response.Code != http.StatusCreated {
		t.Fatalf(
			"profile setup failed: HTTP %d",
			response.Code,
		)
	}

	var created profileResponse

	if err := json.Unmarshal(
		response.Body.Bytes(),
		&created,
	); err != nil {
		t.Fatal(err)
	}

	if !created.Configured ||
		created.Investigator == nil ||
		created.Investigator.FullName() != "John Smith" {
		t.Fatal("unexpected profile response")
	}

	valid, err := store.VerifyPIN("0042")

	if err != nil || !valid {
		t.Fatal("created PIN could not be verified")
	}

	response = profileTestRequest(
		handler,
		http.MethodGet,
		"/api/profile",
		token,
		"",
		"",
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatal("configured profile retrieval failed")
	}

	var loaded profileResponse

	if err := json.Unmarshal(
		response.Body.Bytes(),
		&loaded,
	); err != nil {
		t.Fatal(err)
	}

	if !loaded.Configured ||
		loaded.Investigator == nil ||
		loaded.Investigator.FullName() != "John Smith" {
		t.Fatal("stored profile was not returned")
	}

	if response.Header().Get("Cache-Control") !=
		"no-store" {
		t.Error("profile response missing cache protection")
	}

	var publicFields map[string]json.RawMessage

	if err := json.Unmarshal(
		response.Body.Bytes(),
		&publicFields,
	); err != nil {
		t.Fatal(err)
	}

	if len(publicFields) != 2 ||
		publicFields["configured"] == nil ||
		publicFields["investigator"] == nil {
		t.Error("unexpected public profile fields")
	}

	var investigatorFields map[string]json.RawMessage

	if err := json.Unmarshal(
		publicFields["investigator"],
		&investigatorFields,
	); err != nil {
		t.Fatal(err)
	}

	if len(investigatorFields) != 2 ||
		investigatorFields["first_name"] == nil ||
		investigatorFields["last_name"] == nil {
		t.Error("unexpected investigator information")
	}

	response = profileTestRequest(
		handler,
		http.MethodPost,
		"/api/profile/setup",
		token,
		validProfileSetup,
		"http://"+testProfileHost,
		"application/json",
	)

	if response.Code != http.StatusConflict {
		t.Error("duplicate profile creation accepted")
	}
}

func TestProfileHTTPRejectsInvalidRequests(t *testing.T) {
	cases := []struct {
		name        string
		body        string
		origin      string
		contentType string
		authorized  bool
		status      int
	}{
		{
			"Missing credential",
			validProfileSetup,
			"http://" + testProfileHost,
			"application/json",
			false,
			http.StatusUnauthorized,
		},
		{
			"Missing origin",
			validProfileSetup,
			"",
			"application/json",
			true,
			http.StatusForbidden,
		},
		{
			"Incorrect origin",
			validProfileSetup,
			"https://example.invalid",
			"application/json",
			true,
			http.StatusForbidden,
		},
		{
			"Incorrect content type",
			validProfileSetup,
			"http://" + testProfileHost,
			"text/plain",
			true,
			http.StatusUnsupportedMediaType,
		},
		{
			"Malformed JSON",
			"{",
			"http://" + testProfileHost,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Duplicate PIN",
			`{"pin":"1234","pin":"5678"}`,
			"http://" + testProfileHost,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Unknown property",
			`{"unexpected":true}`,
			"http://" + testProfileHost,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Mismatched PIN",
			`{"first_name":"John","last_name":"Smith","pin":"1234","confirm_pin":"5678"}`,
			"http://" + testProfileHost,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Invalid name",
			`{"first_name":"","last_name":"Smith","pin":"1234","confirm_pin":"1234"}`,
			"http://" + testProfileHost,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Oversized request",
			strings.Repeat("x", maxProfileRequestSize+1),
			"http://" + testProfileHost,
			"application/json",
			true,
			http.StatusRequestEntityTooLarge,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, store, token :=
				newProfileTestServer(t)

			if !tc.authorized {
				token = ""
			}

			response := profileTestRequest(
				handler,
				http.MethodPost,
				"/api/profile/setup",
				token,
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

			_, err := store.Load()

			if err != profile.ErrProfileNotFound {
				t.Error("rejected request affected profile storage")
			}
		})
	}
}

func TestProfileHTTPRequiresAuthentication(t *testing.T) {
	handler, _, _ := newProfileTestServer(t)

	response := profileTestRequest(
		handler,
		http.MethodGet,
		"/api/profile",
		"",
		"",
		"",
		"",
	)

	if response.Code != http.StatusUnauthorized {
		t.Error("unauthenticated profile retrieval accepted")
	}
}
