package server

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

func TestEvidenceBoundaryIntegrityFailures(t *testing.T) {
	cases := []struct {
		name   string
		modify func(string) error
	}{
		{
			name: "same size modification",
			modify: func(path string) error {
				return os.WriteFile(
					path, []byte("modified"), 0600,
				)
			},
		},
		{
			name: "different size modification",
			modify: func(path string) error {
				return os.WriteFile(
					path, []byte("modified evidence"), 0600,
				)
			},
		},
		{
			name:   "missing evidence",
			modify: os.Remove,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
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
						{"Evidence.txt", "original"},
					},
				),
				http.StatusCreated,
			)

			event := added.Events[0]
			attachment := event.Attachments[0]

			relative, err := attachment.RelativePath()

			if err != nil {
				t.Fatal(err)
			}

			target := filepath.Join(
				f.directory,
				f.name,
				filepath.FromSlash(relative),
			)

			if err := tc.modify(target); err != nil {
				t.Fatal(err)
			}

			base := path + "/events/" + event.ID +
				"/attachments/" + attachment.ID

			body := marshalUpdateRequest(t, map[string]any{
				"expected_version": added.VersionToken,
			})

			for _, action := range []string{
				"verify", "open", "reveal",
			} {
				t.Run(action, func(t *testing.T) {
					requireUpdateStatus(
						t,
						timelineHTTP(
							f, "POST", base+"/"+action, body,
						),
						http.StatusConflict,
					)
				})
			}

			current := decodeTimelineResponse(
				t,
				timelineHTTP(f, "GET", path+"/timeline", ""),
				http.StatusOK,
			)

			if current.VersionToken != added.VersionToken ||
				current.AuditCount != added.AuditCount {
				t.Fatal("integrity failure modified timeline")
			}
		})
	}
}

// Generate bounded synthetic data without allocating
// hundreds of megabytes in memory.
type syntheticZeroReader struct{}

func (syntheticZeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func evidenceBoundaryRequest(
	t *testing.T,
	f incidentCreationFixture,
	path string,
	fields map[string]any,
	sizes []int64,
	interrupted bool,
) *http.Request {
	t.Helper()

	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)

	if err := writer.WriteField(
		"event",
		marshalUpdateRequest(t, fields),
	); err != nil {
		t.Fatal(err)
	}

	var readers []io.Reader

	for i, size := range sizes {
		name := "Evidence-" + string(rune('A'+i)) + ".txt"

		if _, err := writer.CreateFormFile(
			"files", name,
		); err != nil {
			t.Fatal(err)
		}

		// Keep the multipart framing in memory, but
		// generate the file contents only as consumed.
		readers = append(
			readers,
			bytes.NewReader(bytes.Clone(buffer.Bytes())),
			io.LimitReader(syntheticZeroReader{}, size),
		)

		buffer.Reset()
	}

	if !interrupted {
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}

		readers = append(
			readers,
			bytes.NewReader(bytes.Clone(buffer.Bytes())),
		)
	}

	request := httptest.NewRequest(
		"POST",
		"http://"+incidentTestHost+path,
		io.MultiReader(readers...),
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

	// Do not rely on a declared Content-Length.
	// Force the handler to enforce actual streamed bytes.
	request.ContentLength = -1

	return request
}

func TestEvidenceBoundaryStreamLimits(t *testing.T) {
	fileLimit := int64(timeline.MaxAttachmentSize)
	batchLimit := int64(incident.MaxEvidenceBatchSize)

	cases := []struct {
		name        string
		sizes       []int64
		interrupted bool
		status      int
	}{
		{
			name:   "single file exceeds limit by one byte",
			sizes:  []int64{fileLimit + 1},
			status: http.StatusRequestEntityTooLarge,
		},
		{
			name: "cumulative batch exceeds limit by one byte",
			sizes: []int64{
				fileLimit,
				fileLimit,
				batchLimit - 2*fileLimit + 1,
			},
			status: http.StatusRequestEntityTooLarge,
		},
		{
			name:        "interrupted multipart stream",
			sizes:       []int64{8192},
			interrupted: true,
			status:      http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newIncidentCreationFixture(t, true)
			path := "/api/incidents/" + f.record.ID

			initial := decodeTimelineResponse(
				t,
				timelineHTTP(f, "GET", path+"/timeline", ""),
				http.StatusOK,
			)

			evidenceDirectory := filepath.Join(
				f.directory, f.name, "evidence",
			)

			before, err := os.ReadDir(evidenceDirectory)

			if err != nil {
				t.Fatal(err)
			}

			request := evidenceBoundaryRequest(
				t, f, path+"/events",
				timelineInput(initial),
				tc.sizes,
				tc.interrupted,
			)

			response := httptest.NewRecorder()

			f.app.httpServer.Handler.ServeHTTP(
				response, request,
			)

			requireUpdateStatus(
				t, response, tc.status,
			)

			current := decodeTimelineResponse(
				t,
				timelineHTTP(f, "GET", path+"/timeline", ""),
				http.StatusOK,
			)

			if current.VersionToken != initial.VersionToken ||
				len(current.Events) != 0 ||
				current.AuditCount != initial.AuditCount {
				t.Fatal("rejected upload modified timeline")
			}

			after, err := os.ReadDir(evidenceDirectory)

			if err != nil {
				t.Fatal(err)
			}

			if len(after) != len(before) {
				t.Fatal("rejected upload created case evidence")
			}
		})
	}
}

func TestEvidenceBoundaryExactFileLimit(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	size := int64(timeline.MaxAttachmentSize)

	request := evidenceBoundaryRequest(
		t, f, path+"/events",
		timelineInput(initial),
		[]int64{size},
		false,
	)

	response := httptest.NewRecorder()

	f.app.httpServer.Handler.ServeHTTP(
		response, request,
	)

	added := decodeTimelineResponse(
		t, response, http.StatusCreated,
	)

	if len(added.Events) != 1 ||
		len(added.Events[0].Attachments) != 1 {
		t.Fatal("boundary-sized evidence not stored")
	}

	event := added.Events[0]
	attachment := event.Attachments[0]

	if attachment.Size != size {
		t.Fatal("stored evidence size differs from upload")
	}

	verifyPath := path + "/events/" + event.ID +
		"/attachments/" + attachment.ID + "/verify"

	requireUpdateStatus(
		t,
		timelineHTTP(
			f, "POST", verifyPath,
			marshalUpdateRequest(t, map[string]any{
				"expected_version": added.VersionToken,
			}),
		),
		http.StatusOK,
	)
}
