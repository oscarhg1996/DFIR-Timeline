package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
)

func TestHuntHistoryAPI(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)
	record := createMutationTestHunt(t, f)

	originalTitle := record.Metadata.Title

	record.Metadata.Title = "Updated history test hunt"

	updated, err := f.store.Update(record)
	if err != nil {
		t.Fatal(err)
	}

	path := "/api/hunts/" + record.ID + "/history"

	response := f.valid(http.MethodGet, path, "")

	if response.Code != http.StatusOK {
		t.Fatalf("history failed: %d %s",
			response.Code, response.Body.String())
	}

	var history struct {
		Revision  uint64                  `json:"revision"`
		Snapshots []hunt.RecoverySnapshot `json:"snapshots"`
		Audit     []hunt.AuditEntry       `json:"audit"`
	}

	if err := json.Unmarshal(
		response.Body.Bytes(), &history,
	); err != nil {
		t.Fatal(err)
	}

	if history.Revision != updated.Revision ||
		len(history.Snapshots) != 1 ||
		len(history.Audit) != 2 {

		t.Fatal("unexpected investigation history")
	}

	snapshot := history.Snapshots[0]

	request := huntRestoreInput{
		Confirm:        true,
		TargetRevision: snapshot.Revision,
		SHA256:         snapshot.SHA256,
	}

	response = f.valid(
		http.MethodPost,
		path+"/restore",
		mutationBody(
			t, updated.Revision, "restore", request,
		),
	)

	if response.Code != http.StatusOK {
		t.Fatalf("restore failed: %d %s",
			response.Code, response.Body.String())
	}

	saved, err := f.store.Get(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	if saved.Revision != updated.Revision+1 ||
		saved.Metadata.Title != originalTitle {
		t.Fatal("incorrect restored investigation")
	}
}

func TestHuntHistoryAPISecurity(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)
	record := createMutationTestHunt(t, f)

	record.Metadata.Title = "Updated security test"

	updated, err := f.store.Update(record)
	if err != nil {
		t.Fatal(err)
	}

	snapshots, err := f.store.ListRecovery(record.ID)
	if err != nil || len(snapshots) != 1 {
		t.Fatal("unable to obtain test snapshot")
	}

	path := "/api/hunts/" + record.ID + "/history"

	response := f.request(
		http.MethodGet, path, "",
		"", "", "application/json",
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatal("unauthenticated history request accepted")
	}

	input := huntRestoreInput{
		Confirm:        true,
		TargetRevision: snapshots[0].Revision,
		SHA256:         snapshots[0].SHA256,
	}

	body := mutationBody(
		t, updated.Revision, "restore", input,
	)

	response = f.request(
		http.MethodPost, path+"/restore", body,
		f.token, "", "application/json",
	)

	if response.Code != http.StatusForbidden {
		t.Fatal("restore without origin accepted")
	}

	input.Confirm = false

	response = f.valid(
		http.MethodPost, path+"/restore",
		mutationBody(
			t, updated.Revision, "restore", input,
		),
	)

	if response.Code != http.StatusBadRequest {
		t.Fatal("unconfirmed restore accepted")
	}

	saved, err := f.store.Get(record.ID)

	if err != nil || saved.Revision != updated.Revision {
		t.Fatal("rejected restore changed the investigation")
	}
}
