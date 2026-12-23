package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"strconv"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
)

func TestHuntEvidenceAPI(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)
	record := createMutationTestHunt(t, f)

	record, err := f.store.AddActivity(
		record.ID,
		record.Revision,
		hunt.ActivityInput{
			Title:    "Evidence API test",
			Category: "Network",
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	activity := record.Activities[len(record.Activities)-1]

	path := "/api/hunts/" + record.ID +
		"/activities/" + activity.ID +
		"/evidence"

	data := []byte("Synthetic query results\n")

	var body bytes.Buffer

	writer := multipart.NewWriter(&body)

	if err := writer.WriteField(
		"revision", strconv.FormatUint(record.Revision, 10),
	); err != nil {
		t.Fatal(err)
	}

	part, err := writer.CreateFormFile(
		"file", "query-results.csv",
	)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	response := f.request(
		http.MethodPost,
		path,
		body.String(),
		f.token,
		"http://"+huntTestHost,
		writer.FormDataContentType(),
	)

	if response.Code != http.StatusCreated {
		t.Fatalf(
			"attachment failed: %d %s",
			response.Code, response.Body.String(),
		)
	}

	var saved hunt.Hunt

	if err := json.Unmarshal(
		response.Body.Bytes(), &saved,
	); err != nil {
		t.Fatal(err)
	}

	updatedActivity := saved.Activities[len(saved.Activities)-1]

	if len(updatedActivity.Evidence) != 1 {
		t.Fatal("attachment metadata missing")
	}

	attachment := updatedActivity.Evidence[0]

	attachmentPath := path + "/" + attachment.ID

	requestBody := mutationBody(
		t, saved.Revision,
		"evidence",
		huntEvidenceRequest{Confirm: true},
	)

	response = f.valid(
		http.MethodPost,
		attachmentPath+"/verify",
		requestBody,
	)

	if response.Code != http.StatusOK {
		t.Fatalf("verification failed: %d", response.Code)
	}

	response = f.valid(
		http.MethodPost,
		attachmentPath+"/download",
		requestBody,
	)

	if response.Code != http.StatusOK ||
		!bytes.Equal(response.Body.Bytes(), data) {

		t.Fatal("incorrect evidence download")
	}

	if response.Header().Get("Content-Type") !=
		"application/octet-stream" {

		t.Fatal("unsafe evidence content type")
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("evidence cache protection missing")
	}

	response = f.request(
		http.MethodPost,
		attachmentPath+"/download",
		requestBody,
		"",
		"http://"+huntTestHost,
		"application/json",
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatal("unauthenticated evidence download accepted")
	}

	response = f.request(
		http.MethodPost,
		attachmentPath+"/remove",
		requestBody,
		f.token,
		"",
		"application/json",
	)

	if response.Code != http.StatusForbidden {
		t.Fatal("evidence removal without origin accepted")
	}

	response = f.valid(
		http.MethodPost,
		attachmentPath+"/remove",
		mutationBody(
			t, saved.Revision,
			"evidence",
			huntEvidenceRequest{Confirm: false},
		),
	)

	if response.Code != http.StatusBadRequest {
		t.Fatal("unconfirmed evidence removal accepted")
	}

	response = f.valid(
		http.MethodPost,
		attachmentPath+"/remove",
		requestBody,
	)

	if response.Code != http.StatusOK {
		t.Fatalf("evidence removal failed: %d", response.Code)
	}

	latest, err := f.store.Get(saved.ID)

	if err != nil {
		t.Fatal(err)
	}

	if len(latest.Activities[len(latest.Activities)-1].Evidence) != 0 {
		t.Fatal("evidence association was not removed")
	}
}
