package server

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestEvidenceSecurityUnauthorizedAccess(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	added := decodeTimelineResponse(
		t,
		evidenceHTTP(
			t, f, "POST", path+"/events",
			timelineInput(initial),
			[]syntheticUpload{
				{"Evidence.txt", "Synthetic evidence"},
			},
		),
		http.StatusCreated,
	)

	event := added.Events[0]
	attachment := event.Attachments[0]

	base := path + "/events/" + event.ID +
		"/attachments/" + attachment.ID

	body := marshalUpdateRequest(t, map[string]any{
		"expected_version": added.VersionToken,
	})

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

	for _, action := range []string{
		"verify", "open", "reveal",
	} {
		for _, tc := range cases {
			t.Run(action+"/"+tc.name, func(t *testing.T) {
				response := timelineHTTPRequest(
					f, "POST", base+"/"+action,
					body, tc.token, tc.origin,
				)

				requireUpdateStatus(
					t, response, tc.status,
				)
			})
		}
	}
}

func TestEvidenceSecurityRestrictedOpening(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	// These contain harmless text, not executable code.
	uploads := []syntheticUpload{
		{"Sample.exe", "Synthetic non-executable content"},
		{"Sample.ps1", "Synthetic non-script content"},
		{"Sample.lnk", "Synthetic non-shortcut content"},
		{"Sample.url", "Synthetic non-shortcut content"},
		{"Sample.html", "Synthetic plain text"},
		{"Sample.pdf.exe", "Synthetic plain text"},
	}

	added := decodeTimelineResponse(
		t,
		evidenceHTTP(
			t, f, "POST", path+"/events",
			timelineInput(initial), uploads,
		),
		http.StatusCreated,
	)

	event := added.Events[0]

	body := marshalUpdateRequest(t, map[string]any{
		"expected_version": added.VersionToken,
	})

	for _, attachment := range event.Attachments {
		t.Run(attachment.OriginalName, func(t *testing.T) {
			base := path + "/events/" + event.ID +
				"/attachments/" + attachment.ID

			requireUpdateStatus(
				t,
				timelineHTTP(
					f, "POST", base+"/verify", body,
				),
				http.StatusOK,
			)

			requireUpdateStatus(
				t,
				timelineHTTP(
					f, "POST", base+"/open", body,
				),
				http.StatusForbidden,
			)
		})
	}
}

func TestEvidenceSecurityAttachmentAssociation(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	first := decodeTimelineResponse(
		t,
		evidenceHTTP(
			t, f, "POST", path+"/events",
			timelineInput(initial),
			[]syntheticUpload{
				{"Evidence.txt", "Synthetic evidence"},
			},
		),
		http.StatusCreated,
	)

	original := first.Events[0]
	attachment := original.Attachments[0]

	fields := timelineInput(first)
	fields["title"] = "Second event"

	second := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "POST", path+"/events",
			marshalUpdateRequest(t, fields),
		),
		http.StatusCreated,
	)

	var otherID string

	for _, event := range second.Events {
		if event.ID != original.ID {
			otherID = event.ID
		}
	}

	if otherID == "" {
		t.Fatal("second event missing")
	}

	body := marshalUpdateRequest(t, map[string]any{
		"expected_version": second.VersionToken,
	})

	wrongEvent := path + "/events/" + otherID +
		"/attachments/" + attachment.ID

	for _, action := range []string{
		"verify", "open", "reveal",
	} {
		requireUpdateStatus(
			t,
			timelineHTTP(
				f, "POST", wrongEvent+"/"+action, body,
			),
			http.StatusNotFound,
		)
	}

	// Remove the association but retain historical evidence.
	fields = timelineInput(second)

	fields["event_revision"] = strconv.FormatUint(
		original.Revision, 10,
	)

	fields["retained_attachment_ids"] = []string{}

	removed := decodeTimelineResponse(
		t,
		evidenceHTTP(
			t, f, "PUT",
			path+"/events/"+original.ID,
			fields, nil,
		),
		http.StatusOK,
	)

	body = marshalUpdateRequest(t, map[string]any{
		"expected_version": removed.VersionToken,
	})

	removedReference := path +
		"/events/" + original.ID +
		"/attachments/" + attachment.ID

	for _, action := range []string{
		"verify", "open", "reveal",
	} {
		requireUpdateStatus(
			t,
			timelineHTTP(
				f, "POST",
				removedReference+"/"+action, body,
			),
			http.StatusNotFound,
		)
	}
}

// Revoke authorization when the handler starts reading
// the multipart body, after its initial authentication.
type revokingEvidenceBody struct {
	reader    io.Reader
	revoke    func()
	triggered bool
}

func (r *revokingEvidenceBody) Read(p []byte) (int, error) {
	if !r.triggered {
		r.triggered = true
		r.revoke()
	}

	return r.reader.Read(p)
}

func TestEvidenceSecurityRevocationDuringUpload(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	var body bytes.Buffer

	writer := multipart.NewWriter(&body)

	if err := writer.WriteField(
		"event",
		marshalUpdateRequest(t, timelineInput(initial)),
	); err != nil {
		t.Fatal(err)
	}

	file, err := writer.CreateFormFile(
		"files", "Evidence.txt",
	)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := io.WriteString(
		file, "Synthetic evidence",
	); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	reader := &revokingEvidenceBody{
		reader: bytes.NewReader(body.Bytes()),
		revoke: f.app.sessions.revokeSession,
	}

	request := httptest.NewRequest(
		"POST",
		"http://"+incidentTestHost+path+"/events",
		reader,
	)

	request.Header.Set(
		"Authorization", "Bearer "+f.token,
	)

	request.Header.Set(
		"Origin", "http://"+incidentTestHost,
	)

	request.Header.Set(
		"Content-Type", writer.FormDataContentType(),
	)

	response := httptest.NewRecorder()

	f.app.httpServer.Handler.ServeHTTP(
		response, request,
	)

	if !reader.triggered {
		t.Fatal("request body was never consumed")
	}

	requireUpdateStatus(
		t, response, http.StatusUnauthorized,
	)

	// Read through the store directly because the
	// investigator's HTTP session has been revoked.
	current, err := f.store.LoadTimelineByID(
		f.record.ID,
	)

	if err != nil {
		t.Fatal(err)
	}

	if current.VersionToken != initial.VersionToken ||
		len(current.Document.Events) != 0 ||
		len(current.Document.Audit) != 0 {
		t.Fatal("revoked upload modified timeline")
	}
}
