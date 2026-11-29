package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

const settingsOrigin = "http://" + testProfileHost

const validNameUpdate = `{
    "first_name":"Jane",
    "last_name":"Doe"
}`

const validPINUpdate = `{
    "current_pin":"0042",
    "new_pin":"0099",
    "confirm_pin":"0099"
}`

func newSettingsTestServer(
	t *testing.T,
) (http.Handler, *profile.Store, string) {
	t.Helper()

	handler, store, token := newProfileTestServer(t)

	_, err := store.Create(
		"John",
		"Smith",
		"0042",
	)

	if err != nil {
		t.Fatal(err)
	}

	return handler, store, token
}

func TestSettingsHTTPUpdateName(t *testing.T) {
	handler, store, token :=
		newSettingsTestServer(t)

	response := profileTestRequest(
		handler,
		http.MethodPut,
		"/api/profile/name",
		token,
		validNameUpdate,
		settingsOrigin,
		"application/json",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"name update failed: HTTP %d",
			response.Code,
		)
	}

	var updated profileResponse

	if err := json.Unmarshal(
		response.Body.Bytes(),
		&updated,
	); err != nil {
		t.Fatal(err)
	}

	if !updated.Configured ||
		updated.Investigator == nil ||
		updated.Investigator.FullName() != "Jane Doe" {
		t.Fatal("unexpected updated profile")
	}

	loaded, err := store.Load()

	if err != nil ||
		loaded.FullName() != "Jane Doe" {
		t.Error("updated name was not persisted")
	}

	valid, err := store.VerifyPIN("0042")

	if err != nil || !valid {
		t.Error("name update changed existing PIN")
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Error("response missing cache protection")
	}

	var fields map[string]json.RawMessage

	if err := json.Unmarshal(
		response.Body.Bytes(),
		&fields,
	); err != nil {
		t.Fatal(err)
	}

	if len(fields) != 2 ||
		fields["configured"] == nil ||
		fields["investigator"] == nil {
		t.Error("unexpected profile response fields")
	}

	var investigatorFields map[string]json.RawMessage

	if err := json.Unmarshal(
		fields["investigator"],
		&investigatorFields,
	); err != nil {
		t.Fatal(err)
	}

	if len(investigatorFields) != 2 ||
		investigatorFields["first_name"] == nil ||
		investigatorFields["last_name"] == nil {
		t.Error("unexpected investigator response fields")
	}
}

func TestSettingsHTTPChangePIN(t *testing.T) {
	handler, store, token :=
		newSettingsTestServer(t)

	response := profileTestRequest(
		handler,
		http.MethodPut,
		"/api/profile/pin",
		token,
		validPINUpdate,
		settingsOrigin,
		"application/json",
	)

	if response.Code != http.StatusNoContent {
		t.Fatalf(
			"PIN update failed: HTTP %d",
			response.Code,
		)
	}

	if response.Body.Len() != 0 {
		t.Error("PIN update returned unexpected data")
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Error("response missing cache protection")
	}

	valid, err := store.VerifyPIN("0042")

	if err != nil || valid {
		t.Error("previous PIN remains valid")
	}

	valid, err = store.VerifyPIN("0099")

	if err != nil || !valid {
		t.Error("new PIN was not persisted")
	}

	investigator, err := store.Load()

	if err != nil ||
		investigator.FullName() != "John Smith" {
		t.Error("PIN update modified investigator name")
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
		t.Error("PIN change invalidated active session")
	}
}

func TestSettingsHTTPIncorrectPINAllowsRetry(t *testing.T) {
	handler, store, token :=
		newSettingsTestServer(t)

	response := profileTestRequest(
		handler,
		http.MethodPut,
		"/api/profile/pin",
		token,
		`{
            "current_pin":"1111",
            "new_pin":"0099",
            "confirm_pin":"0099"
        }`,
		settingsOrigin,
		"application/json",
	)

	if response.Code != http.StatusForbidden {
		t.Errorf(
			"expected HTTP 403, received %d",
			response.Code,
		)
	}

	valid, err := store.VerifyPIN("0042")

	if err != nil || !valid {
		t.Fatal("rejected update modified existing PIN")
	}

	response = profileTestRequest(
		handler,
		http.MethodPut,
		"/api/profile/pin",
		token,
		validPINUpdate,
		settingsOrigin,
		"application/json",
	)

	if response.Code != http.StatusNoContent {
		t.Error("correct PIN could not be used immediately")
	}
}

func TestSettingsHTTPRejectsInvalidRequests(t *testing.T) {
	cases := []struct {
		name        string
		path        string
		body        string
		origin      string
		contentType string
		authorized  bool
		status      int
	}{
		{
			"Unauthenticated name update",
			"/api/profile/name",
			validNameUpdate,
			settingsOrigin,
			"application/json",
			false,
			http.StatusUnauthorized,
		},
		{
			"Unauthenticated PIN update",
			"/api/profile/pin",
			validPINUpdate,
			settingsOrigin,
			"application/json",
			false,
			http.StatusUnauthorized,
		},
		{
			"Missing name update origin",
			"/api/profile/name",
			validNameUpdate,
			"",
			"application/json",
			true,
			http.StatusForbidden,
		},
		{
			"Incorrect PIN update origin",
			"/api/profile/pin",
			validPINUpdate,
			"https://example.invalid",
			"application/json",
			true,
			http.StatusForbidden,
		},
		{
			"Incorrect content type",
			"/api/profile/name",
			validNameUpdate,
			settingsOrigin,
			"text/plain",
			true,
			http.StatusUnsupportedMediaType,
		},
		{
			"Invalid name",
			"/api/profile/name",
			`{"first_name":"123","last_name":"Doe"}`,
			settingsOrigin,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Missing name",
			"/api/profile/name",
			`{"first_name":"Jane"}`,
			settingsOrigin,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Duplicate name",
			"/api/profile/name",
			`{"first_name":"Jane","first_name":"John","last_name":"Doe"}`,
			settingsOrigin,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Unexpected name update property",
			"/api/profile/name",
			`{"first_name":"Jane","last_name":"Doe","admin":true}`,
			settingsOrigin,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Invalid new PIN",
			"/api/profile/pin",
			`{"current_pin":"0042","new_pin":"123","confirm_pin":"123"}`,
			settingsOrigin,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Invalid current PIN format",
			"/api/profile/pin",
			`{"current_pin":"abcd","new_pin":"0099","confirm_pin":"0099"}`,
			settingsOrigin,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Mismatched PIN confirmation",
			"/api/profile/pin",
			`{"current_pin":"0042","new_pin":"0099","confirm_pin":"1234"}`,
			settingsOrigin,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Numeric PIN",
			"/api/profile/pin",
			`{"current_pin":42,"new_pin":"0099","confirm_pin":"0099"}`,
			settingsOrigin,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Malformed JSON",
			"/api/profile/pin",
			"{",
			settingsOrigin,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Trailing JSON",
			"/api/profile/pin",
			validPINUpdate + ` {}`,
			settingsOrigin,
			"application/json",
			true,
			http.StatusBadRequest,
		},
		{
			"Oversized request",
			"/api/profile/pin",
			strings.Repeat("x", maxProfileRequestSize+1),
			settingsOrigin,
			"application/json",
			true,
			http.StatusRequestEntityTooLarge,
		},
	}

	handler, store, token :=
		newSettingsTestServer(t)

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			credential := token

			if !tc.authorized {
				credential = ""
			}

			response := profileTestRequest(
				handler,
				http.MethodPut,
				tc.path,
				credential,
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

			investigator, err := store.Load()

			if err != nil ||
				investigator.FullName() != "John Smith" {
				t.Error("rejected request changed profile")
			}

			valid, err := store.VerifyPIN("0042")

			if err != nil || !valid {
				t.Error("rejected request changed PIN")
			}
		})
	}
}

func TestSettingsHTTPRejectsMissingProfile(t *testing.T) {
	handler, _, token :=
		newProfileTestServer(t)

	cases := []struct {
		path string
		body string
	}{
		{
			"/api/profile/name",
			validNameUpdate,
		},
		{
			"/api/profile/pin",
			validPINUpdate,
		},
	}

	for _, tc := range cases {
		response := profileTestRequest(
			handler,
			http.MethodPut,
			tc.path,
			token,
			tc.body,
			settingsOrigin,
			"application/json",
		)

		if response.Code != http.StatusConflict {
			t.Errorf(
				"expected HTTP 409, received %d",
				response.Code,
			)
		}
	}
}

func TestSettingsHTTPRejectsGET(t *testing.T) {
	handler, _, token :=
		newSettingsTestServer(t)

	for _, path := range []string{
		"/api/profile/name",
		"/api/profile/pin",
	} {
		response := profileTestRequest(
			handler,
			http.MethodGet,
			path,
			token,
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
}
