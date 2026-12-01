package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestPDFExportAPI(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID
	exportPath := path + "/timeline/export/pdf"
	origin := "http://" + incidentTestHost

	incidentResponse := timelineHTTP(f, "GET", path, "")
	requireUpdateStatus(t, incidentResponse, http.StatusOK)

	var metadata struct {
		VersionToken string `json:"version_token"`
	}

	if err := json.Unmarshal(
		incidentResponse.Body.Bytes(), &metadata,
	); err != nil {
		t.Fatal(err)
	}

	if len(metadata.VersionToken) != 64 {
		t.Fatal("invalid incident version token")
	}

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	current := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "POST", path+"/events",
			marshalUpdateRequest(t, timelineInput(initial)),
		),
		http.StatusCreated,
	)

	payload := func(confirm bool, incident, timeline string) string {
		return marshalUpdateRequest(t, map[string]any{
			"confirm":          confirm,
			"incident_version": incident,
			"timeline_version": timeline,
		})
	}

	validBody := payload(
		true,
		metadata.VersionToken,
		current.VersionToken,
	)

	wrongVersion := strings.Repeat("0", 64)
	if wrongVersion == metadata.VersionToken {
		wrongVersion = strings.Repeat("1", 64)
	}

	cases := []struct {
		name   string
		method string
		path   string
		body   string
		token  string
		origin string
		status int
	}{
		{
			"missing token", "POST", exportPath,
			validBody, "", origin, 401,
		},
		{
			"invalid token", "POST", exportPath,
			validBody, "invalid", origin, 401,
		},
		{
			"missing origin", "POST", exportPath,
			validBody, f.token, "", 403,
		},
		{
			"foreign origin", "POST", exportPath,
			validBody, f.token, "https://example.invalid", 403,
		},
		{
			"confirmation denied", "POST", exportPath,
			payload(false, metadata.VersionToken, current.VersionToken),
			f.token, origin, 400,
		},
		{
			"missing confirmation", "POST", exportPath,
			marshalUpdateRequest(t, map[string]any{
				"incident_version": metadata.VersionToken,
				"timeline_version": current.VersionToken,
			}),
			f.token, origin, 400,
		},
		{
			"invalid incident version", "POST", exportPath,
			payload(true, "invalid", current.VersionToken),
			f.token, origin, 400,
		},
		{
			"invalid timeline version", "POST", exportPath,
			payload(true, metadata.VersionToken, "invalid"),
			f.token, origin, 400,
		},
		{
			"incorrect incident version", "POST", exportPath,
			payload(true, wrongVersion, current.VersionToken),
			f.token, origin, 409,
		},
		{
			"stale timeline version", "POST", exportPath,
			payload(true, metadata.VersionToken, initial.VersionToken),
			f.token, origin, 409,
		},
		{
			"malformed JSON", "POST", exportPath,
			"{", f.token, origin, 400,
		},
		{
			"trailing JSON", "POST", exportPath,
			validBody + "{}", f.token, origin, 400,
		},
		{
			"unknown field", "POST", exportPath,
			strings.TrimSuffix(validBody, "}") + `,"filename":"test.pdf"}`,
			f.token, origin, 400,
		},
		{
			"invalid identifier", "POST",
			"/api/incidents/invalid/timeline/export/pdf",
			validBody, f.token, origin, 400,
		},
		{
			"unsupported method", "GET", exportPath,
			"", f.token, origin, 405,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := timelineHTTPRequest(
				f, tc.method, tc.path, tc.body,
				tc.token, tc.origin,
			)

			requireUpdateStatus(t, response, tc.status)

			if bytes.HasPrefix(response.Body.Bytes(), []byte("%PDF-")) {
				t.Fatal("rejected request returned PDF data")
			}
		})
	}

	t.Run("successful export", func(t *testing.T) {
		response := timelineHTTP(
			f, "POST", exportPath, validBody,
		)

		if response.Code != http.StatusOK {
			t.Fatalf(
				"expected HTTP 200, received %d: %s",
				response.Code, response.Body.String(),
			)
		}

		if response.Header().Get("Content-Type") != "application/pdf" {
			t.Fatal("incorrect PDF content type")
		}

		expectedFilename := `attachment; filename="DFIR-Timeline-` +
			f.record.ID + `.pdf"`

		if response.Header().Get("Content-Disposition") != expectedFilename {
			t.Fatal("incorrect download filename")
		}

		if !strings.Contains(
			response.Header().Get("Cache-Control"), "no-store",
		) {
			t.Fatal("PDF response does not prohibit caching")
		}

		data := response.Body.Bytes()

		if !bytes.HasPrefix(data, []byte("%PDF-")) ||
			!bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF")) {
			t.Fatal("invalid PDF response")
		}
	})

	persisted := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if persisted.VersionToken != current.VersionToken ||
		persisted.AuditCount != current.AuditCount {
		t.Fatal("PDF export modified the saved timeline")
	}

	after := timelineHTTP(f, "GET", path, "")
	requireUpdateStatus(t, after, http.StatusOK)

	var afterMetadata struct {
		VersionToken string `json:"version_token"`
	}

	if err := json.Unmarshal(
		after.Body.Bytes(), &afterMetadata,
	); err != nil {
		t.Fatal(err)
	}

	if afterMetadata.VersionToken != metadata.VersionToken {
		t.Fatal("PDF export modified investigation metadata")
	}
}
