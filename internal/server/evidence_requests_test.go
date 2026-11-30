package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

type syntheticUpload struct {
	name    string
	content string
}

func evidenceHTTPRequest(
	t *testing.T,
	f incidentCreationFixture,
	method string,
	path string,
	metadata string,
	uploads []syntheticUpload,
	token string,
	origin string,
	metadataFirst bool,
) *httptest.ResponseRecorder {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	writeMetadata := func() {
		if err := writer.WriteField("event", metadata); err != nil {
			t.Fatal(err)
		}
	}

	if metadataFirst {
		writeMetadata()
	}

	for _, upload := range uploads {
		part, err := writer.CreateFormFile(
			"files", upload.name,
		)

		if err != nil {
			t.Fatal(err)
		}

		if _, err := part.Write(
			[]byte(upload.content),
		); err != nil {
			t.Fatal(err)
		}
	}

	if !metadataFirst {
		writeMetadata()
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(
		method,
		"http://"+incidentTestHost+path,
		&body,
	)

	request.Header.Set(
		"Content-Type", writer.FormDataContentType(),
	)

	if token != "" {
		request.Header.Set(
			"Authorization", "Bearer "+token,
		)
	}

	if origin != "" {
		request.Header.Set("Origin", origin)
	}

	response := httptest.NewRecorder()

	f.app.httpServer.Handler.ServeHTTP(
		response, request,
	)

	return response
}

func evidenceHTTP(
	t *testing.T,
	f incidentCreationFixture,
	method string,
	path string,
	fields map[string]any,
	uploads []syntheticUpload,
) *httptest.ResponseRecorder {
	t.Helper()

	return evidenceHTTPRequest(
		t, f, method, path,
		marshalUpdateRequest(t, fields),
		uploads, f.token,
		"http://"+incidentTestHost,
		true,
	)
}

func TestEvidenceAPIEventLifecycle(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	content := "Synthetic evidence for investigation"

	added := decodeTimelineResponse(
		t,
		evidenceHTTP(
			t, f, "POST", path+"/events",
			timelineInput(initial),
			[]syntheticUpload{
				{"Email.eml", content},
				{"Trace.csv", "synthetic trace"},
			},
		),
		http.StatusCreated,
	)

	if len(added.Events) != 1 ||
		len(added.Events[0].Attachments) != 2 ||
		added.RevisionExact != "1" ||
		added.AuditCount != 1 {
		t.Fatal("evidence event not persisted")
	}

	event := added.Events[0]
	attachment := event.Attachments[0]
	digest := sha256.Sum256([]byte(content))

	if attachment.OriginalName != "Email.eml" ||
		attachment.Size != int64(len(content)) ||
		attachment.SHA256 != hex.EncodeToString(digest[:]) {
		t.Fatal("incorrect server-generated evidence metadata")
	}

	// Replace one association and add another file.
	fields := timelineInput(added)

	fields["event_revision"] = strconv.FormatUint(
		event.Revision, 10,
	)

	fields["retained_attachment_ids"] = []string{
		attachment.ID,
	}

	eventPath := path + "/events/" + event.ID

	edited := decodeTimelineResponse(
		t,
		evidenceHTTP(
			t, f, "PUT", eventPath, fields,
			[]syntheticUpload{
				{"Device.csv", "synthetic device logs"},
			},
		),
		http.StatusOK,
	)

	attachments := edited.Events[0].Attachments

	if len(attachments) != 2 ||
		attachments[0].ID != attachment.ID ||
		attachments[1].OriginalName != "Device.csv" ||
		edited.AuditCount != 2 {
		t.Fatal("evidence edit not persisted")
	}

	// Ordinary JSON event editing must preserve evidence.
	fields = timelineInput(edited)

	fields["event_revision"] = strconv.FormatUint(
		edited.Events[0].Revision, 10,
	)

	fields["description"] = "Updated description"

	ordinaryEdit := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "PUT", eventPath,
			marshalUpdateRequest(t, fields),
		),
		http.StatusOK,
	)

	if len(ordinaryEdit.Events[0].Attachments) != 2 {
		t.Fatal("ordinary edit removed evidence")
	}

	// An explicitly empty retained list removes associations.
	fields = timelineInput(ordinaryEdit)

	fields["event_revision"] = strconv.FormatUint(
		ordinaryEdit.Events[0].Revision, 10,
	)

	fields["retained_attachment_ids"] = []string{}

	removed := decodeTimelineResponse(
		t,
		evidenceHTTP(
			t, f, "PUT", eventPath,
			fields, nil,
		),
		http.StatusOK,
	)

	if len(removed.Events[0].Attachments) != 0 ||
		removed.AuditCount != 4 {
		t.Fatal("evidence association removal failed")
	}

	reloaded := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if reloaded.VersionToken != removed.VersionToken {
		t.Fatal("evidence timeline did not persist")
	}

	requireOriginalRecord(t, f)
}

func TestEvidenceAPIAuthenticationAndOrigin(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	metadata := marshalUpdateRequest(
		t, timelineInput(initial),
	)

	cases := []struct {
		name   string
		token  string
		origin string
		status int
	}{
		{"missing token", "", "http://" + incidentTestHost, 401},
		{"invalid token", "invalid", "http://" + incidentTestHost, 401},
		{"missing origin", f.token, "", 403},
		{"foreign origin", f.token, "https://example.invalid", 403},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := evidenceHTTPRequest(
				t, f, "POST", path+"/events",
				metadata,
				[]syntheticUpload{
					{"Evidence.txt", "synthetic"},
				},
				tc.token, tc.origin, true,
			)

			requireUpdateStatus(t, response, tc.status)
		})
	}

	current := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if current.VersionToken != initial.VersionToken {
		t.Fatal("unauthorized upload modified timeline")
	}
}

func TestEvidenceAPIRejectsUnsafeFilenames(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	for _, filename := range []string{
		"../outside.txt",
		`..\outside.txt`,
		`C:\outside.txt`,
		"/absolute.txt",
		"file.txt:stream",
		"CON.txt",
		"NUL",
		"file.txt.",
	} {
		t.Run(filename, func(t *testing.T) {
			response := evidenceHTTP(
				t, f, "POST", path+"/events",
				timelineInput(initial),
				[]syntheticUpload{
					{filename, "synthetic"},
				},
			)

			requireUpdateStatus(t, response, 400)
		})
	}

	current := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if current.VersionToken != initial.VersionToken {
		t.Fatal("unsafe filename modified timeline")
	}
}

func TestEvidenceAPIRejectsInvalidMetadata(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	fields := timelineInput(initial)

	// Attachment IDs, file paths and hashes are not
	// accepted as client-supplied attachment metadata.
	fields["attachments"] = []map[string]any{
		{
			"attachment_id": "spoofed",
			"sha256":        strings.Repeat("0", 64),
		},
	}

	requireUpdateStatus(
		t,
		evidenceHTTP(
			t, f, "POST", path+"/events",
			fields, nil,
		),
		400,
	)

	cases := []string{
		"null",
		"{",
		`{"title":"a","title":"b"}`,
		`{"title":null}`,
		`{"unknown_field":true}`,
	}

	for _, metadata := range cases {
		requireUpdateStatus(
			t,
			evidenceHTTPRequest(
				t, f, "POST", path+"/events",
				metadata, nil, f.token,
				"http://"+incidentTestHost, true,
			),
			400,
		)
	}
}

func TestEvidenceAPIRejectsFileBeforeMetadata(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	response := evidenceHTTPRequest(
		t, f, "POST", path+"/events",
		marshalUpdateRequest(t, timelineInput(initial)),
		[]syntheticUpload{
			{"Evidence.txt", "synthetic"},
		},
		f.token,
		"http://"+incidentTestHost,
		false,
	)

	requireUpdateStatus(t, response, 400)
}

func TestEvidenceAPIRejectsStaleVersion(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	fields := timelineInput(initial)
	fields["expected_version"] = strings.Repeat("0", 64)

	requireUpdateStatus(
		t,
		evidenceHTTP(
			t, f, "POST", path+"/events",
			fields,
			[]syntheticUpload{
				{"Evidence.txt", "synthetic"},
			},
		),
		409,
	)

	current := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if current.VersionToken != initial.VersionToken {
		t.Fatal("stale upload modified timeline")
	}
}

func TestEvidenceAPIRejectsExcessiveAttachments(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	uploads := make([]syntheticUpload, 21)

	for i := range uploads {
		uploads[i] = syntheticUpload{
			fmt.Sprintf("Evidence-%d.txt", i),
			"synthetic",
		}
	}

	requireUpdateStatus(
		t,
		evidenceHTTP(
			t, f, "POST", path+"/events",
			timelineInput(initial), uploads,
		),
		400,
	)
}

func TestEvidenceAPIRejectsOversizedRequest(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	request := httptest.NewRequest(
		"POST",
		"http://"+incidentTestHost+
			"/api/incidents/"+f.record.ID+"/events",
		strings.NewReader("synthetic"),
	)

	request.Header.Set(
		"Authorization", "Bearer "+f.token,
	)

	request.Header.Set(
		"Origin", "http://"+incidentTestHost,
	)

	request.Header.Set(
		"Content-Type",
		"multipart/form-data; boundary=synthetic",
	)

	// Test the declared request limit without allocating
	// hundreds of megabytes of synthetic data.
	request.ContentLength =
		int64(maxEvidenceRequestSize) + 1

	response := httptest.NewRecorder()

	f.app.httpServer.Handler.ServeHTTP(response, request)

	requireUpdateStatus(t, response, 413)
}

func TestEvidenceAPIRejectsOversizedMetadata(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	response := evidenceHTTPRequest(
		t, f, "POST", path+"/events",
		strings.Repeat(" ", maxIncidentRequestSize+1),
		nil,
		f.token,
		"http://"+incidentTestHost,
		true,
	)

	requireUpdateStatus(t, response, 413)
}
