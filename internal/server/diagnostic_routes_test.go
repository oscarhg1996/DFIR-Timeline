package server

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/diagnostics"
)

func TestDiagnosticExportRequiresAuthentication(t *testing.T) {
	manager, err := newSessionManager()
	if err != nil {
		t.Fatal(err)
	}
	defer manager.shutdown()

	logger, err := diagnostics.New(t.TempDir(), "0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	if err := logger.Record(
		diagnostics.ApplicationStarted,
	); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	origin := "http://127.0.0.1:12345"

	registerDiagnosticRoutes(
		mux, manager, logger, origin,
	)

	cases := []struct {
		name   string
		method string
		token  string
		status int
	}{
		{"missing token", "POST", "", 401},
		{"invalid token", "POST", "invalid", 401},
		{"unsupported method", "GET", "", 405},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(
				tc.method,
				origin+"/api/diagnostics/export",
				strings.NewReader(`{"confirm":true}`),
			)

			request.Header.Set("Origin", origin)
			request.Header.Set(
				"Content-Type", "application/json",
			)

			if tc.token != "" {
				request.Header.Set(
					"Authorization", "Bearer "+tc.token,
				)
			}

			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)

			if response.Code != tc.status {
				t.Fatalf(
					"expected %d, received %d",
					tc.status, response.Code,
				)
			}

			if response.Header().Get("Content-Type") ==
				"application/zip" {
				t.Fatal("rejected request received ZIP response")
			}
		})
	}
}

func TestOperationalDiagnosticsPrivacy(t *testing.T) {
	logger, err := diagnostics.New(t.TempDir(), "0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	cases := []struct {
		path   string
		status int
	}{
		{
			"/api/incidents/synthetic-private-id/timeline/export/pdf",
			503,
		},
		{
			"/api/incidents/synthetic-private-id/evidence/file",
			500,
		},
		{
			"/api/incidents/synthetic-private-id/timeline/export/pdf",
			400,
		},
		{
			"/api/incidents/synthetic-private-id/timeline/export/pdf",
			401,
		},
		{
			"/api/incidents/synthetic-private-id/evidence/file",
			200,
		},
		{
			"/api/profile",
			500,
		},
	}

	for _, tc := range cases {
		handler := diagnosticOperations(
			logger,
			http.HandlerFunc(func(
				w http.ResponseWriter,
				r *http.Request,
			) {
				w.WriteHeader(tc.status)
				_, _ = w.Write(
					[]byte("synthetic-private-response"),
				)
			}),
		)

		request := httptest.NewRequest(
			"POST",
			tc.path+"?private=synthetic-private-query",
			strings.NewReader("synthetic-private-body"),
		)

		request.Header.Set(
			"Authorization",
			"Bearer synthetic-private-token",
		)

		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		if response.Code != tc.status {
			t.Fatal("middleware changed response status")
		}
	}

	data, err := logger.Export(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	archive, err := zip.NewReader(
		bytes.NewReader(data), int64(len(data)),
	)
	if err != nil {
		t.Fatal(err)
	}

	var records bytes.Buffer

	for _, entry := range archive.File {
		file, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}

		_, err = io.Copy(&records, file)
		file.Close()

		if err != nil {
			t.Fatal(err)
		}
	}

	text := records.String()

	if strings.Contains(text, "synthetic-private") {
		t.Fatal("sensitive request or response data logged")
	}

	if strings.Count(text, "\n") != 2 {
		t.Fatal("unexpected number of diagnostic records")
	}

	if strings.Count(text, `"event":"pdf_export_failed"`) != 1 {
		t.Fatal("incorrect PDF diagnostic coverage")
	}

	if strings.Count(text, `"event":"evidence_operation_failed"`) != 1 {
		t.Fatal("incorrect evidence diagnostic coverage")
	}
}

func TestDiagnosticExportAuthenticated(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	logger, err := diagnostics.New(t.TempDir(), "0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	if err := logger.Record(
		diagnostics.ApplicationStarted,
	); err != nil {
		t.Fatal(err)
	}

	origin := "http://" + incidentTestHost
	mux := http.NewServeMux()

	registerDiagnosticRoutes(
		mux, f.app.sessions, logger, origin,
	)

	cases := []struct {
		name   string
		origin string
		body   string
		status int
	}{
		{"missing origin", "", `{"confirm":true}`, 403},
		{"foreign origin", "https://example.invalid", `{"confirm":true}`, 403},
		{"confirmation denied", origin, `{"confirm":false}`, 400},
		{"missing confirmation", origin, `{}`, 400},
		{"malformed JSON", origin, `{`, 400},
		{"trailing JSON", origin, `{"confirm":true}{}`, 400},
		{"unknown field", origin, `{"confirm":true,"path":"private"}`, 400},
		{"duplicate field", origin, `{"confirm":false,"confirm":true}`, 400},
		{"successful export", origin, `{"confirm":true}`, 200},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(
				"POST",
				origin+"/api/diagnostics/export",
				strings.NewReader(tc.body),
			)

			request.Header.Set(
				"Authorization", "Bearer "+f.token,
			)

			request.Header.Set(
				"Content-Type", "application/json",
			)

			if tc.origin != "" {
				request.Header.Set("Origin", tc.origin)
			}

			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)

			if response.Code != tc.status {
				t.Fatalf(
					"expected %d, received %d",
					tc.status, response.Code,
				)
			}

			if tc.status != 200 {
				if response.Header().Get("Content-Type") ==
					"application/zip" {
					t.Fatal("rejected request returned archive")
				}
				return
			}

			if response.Header().Get("Content-Type") !=
				"application/zip" {
				t.Fatal("invalid ZIP content type")
			}

			if response.Header().Get("Cache-Control") !=
				"no-store" {
				t.Fatal("diagnostic response permits caching")
			}

			data := response.Body.Bytes()

			archive, err := zip.NewReader(
				bytes.NewReader(data), int64(len(data)),
			)
			if err != nil {
				t.Fatal(err)
			}

			if len(archive.File) != 1 ||
				archive.File[0].Name != "diagnostic-0.jsonl" {
				t.Fatal("unexpected archive contents")
			}
		})
	}
}
