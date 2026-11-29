package incident

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeRecoveryFixture(
	t *testing.T,
	path string,
	record Incident,
) []byte {
	t.Helper()

	data, err := Encode(record)

	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	return data
}

func TestRecoveryScanHealthyIncident(t *testing.T) {
	store, _ := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	result, err := store.InspectRecovery(name)

	if err != nil {
		t.Fatal(err)
	}

	if !result.Current.Valid ||
		result.Current.Revision != 1 ||
		result.Current.Kind != RecoveryCurrent {
		t.Error("current incident was not validated")
	}

	if len(result.Candidates) != 0 {
		t.Error("unexpected recovery candidates")
	}
}

func TestRecoveryScanExistingSnapshots(t *testing.T) {
	store, _ := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	input := testUpdateInput(record)
	input.Title = "Second Revision"

	if _, err := store.Update(name, 1, input); err != nil {
		t.Fatal(err)
	}

	input.Title = "Third Revision"

	if _, err := store.Update(name, 2, input); err != nil {
		t.Fatal(err)
	}

	result, err := store.InspectRecovery(name)

	if err != nil {
		t.Fatal(err)
	}

	if !result.Current.Valid ||
		result.Current.Revision != 3 {
		t.Error("incorrect current revision")
	}

	if len(result.Candidates) != 2 {
		t.Fatal("incorrect recovery candidate count")
	}

	for index, revision := range []uint64{2, 1} {
		candidate := result.Candidates[index]

		if !candidate.Valid ||
			candidate.Revision != revision ||
			candidate.Kind != RecoverySnapshot {
			t.Error("incorrect recovery snapshot")
		}
	}
}

func TestRecoveryScanInterruptedSave(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	pending := record
	pending.Revision = 2
	pending.Metadata.Title = "Interrupted Update"
	pending.UpdatedAt = record.UpdatedAt.Add(time.Minute)

	filename := ".pending-" + record.ID + ".json"

	path := filepath.Join(directory, name, filename)

	data := writeRecoveryFixture(
		t,
		path,
		pending,
	)

	result, err := store.InspectRecovery(name)

	if err != nil {
		t.Fatal(err)
	}

	if result.Current.Revision != 1 {
		t.Error("pending save was automatically promoted")
	}

	if len(result.Candidates) != 1 {
		t.Fatal("pending candidate missing")
	}

	candidate := result.Candidates[0]

	if !candidate.Valid ||
		candidate.Kind != RecoveryPending ||
		candidate.Revision != 2 {
		t.Error("incorrect pending candidate")
	}

	digest := sha256.Sum256(data)

	if candidate.SHA256 != hex.EncodeToString(digest[:]) {
		t.Error("incorrect candidate hash")
	}

	after, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(data, after) {
		t.Error("recovery scan modified pending data")
	}
}

func TestRecoveryScanCorruptedCurrent(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	input := testUpdateInput(record)
	input.Title = "Updated Investigation"

	if _, err := store.Update(name, 1, input); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		directory,
		name,
		"incident.json",
	)

	corrupted := []byte("{invalid")

	if err := os.WriteFile(
		path,
		corrupted,
		0600,
	); err != nil {
		t.Fatal(err)
	}

	result, err := store.InspectRecovery(name)

	if err != nil {
		t.Fatal(err)
	}

	if result.Current.Valid ||
		result.Current.Problem != "invalid_record" {
		t.Error("corruption was not identified")
	}

	if len(result.Candidates) != 1 ||
		!result.Candidates[0].Valid {
		t.Error("valid recovery snapshot not discovered")
	}

	after, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(corrupted, after) {
		t.Error("corrupted source file was modified")
	}
}

func TestRecoveryScanMissingCurrent(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(
		filepath.Join(
			directory,
			name,
			"incident.json",
		),
	); err != nil {
		t.Fatal(err)
	}

	result, err := store.InspectRecovery(name)

	if err != nil {
		t.Fatal(err)
	}

	if result.Current.Valid ||
		result.Current.Problem != "file_missing" {
		t.Error("missing incident was not identified")
	}
}

func TestRecoveryScanRejectsForeignIncident(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	foreign := testIncident(t)

	writeRecoveryFixture(
		t,
		filepath.Join(
			directory,
			name,
			"recovery",
			recoveryFilename(1),
		),
		foreign,
	)

	result, err := store.InspectRecovery(name)

	if err != nil {
		t.Fatal(err)
	}

	if len(result.Candidates) != 1 {
		t.Fatal("recovery candidate missing")
	}

	candidate := result.Candidates[0]

	if candidate.Valid ||
		candidate.Problem != "incident_id_mismatch" {
		t.Error("foreign incident accepted")
	}
}

func TestRecoveryScanRejectsRevisionMismatch(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	writeRecoveryFixture(
		t,
		filepath.Join(
			directory,
			name,
			"recovery",
			recoveryFilename(9),
		),
		record,
	)

	result, err := store.InspectRecovery(name)

	if err != nil {
		t.Fatal(err)
	}

	if len(result.Candidates) != 1 {
		t.Fatal("recovery candidate missing")
	}

	candidate := result.Candidates[0]

	if candidate.Valid ||
		candidate.Problem != "revision_mismatch" {
		t.Error("mismatched revision accepted")
	}
}

func TestRecoveryScanIgnoresUnrelatedFiles(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		directory,
		name,
		"recovery",
		"unrelated.txt",
	)

	if err := os.WriteFile(
		path,
		[]byte("Synthetic unrelated content"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	result, err := store.InspectRecovery(name)

	if err != nil {
		t.Fatal(err)
	}

	if len(result.Candidates) != 0 {
		t.Error("unrelated file was treated as recovery data")
	}
}

func TestRecoveryScanRejectsOversizedCandidate(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		directory,
		name,
		"recovery",
		recoveryFilename(1),
	)

	if err := os.WriteFile(
		path,
		make([]byte, MaxIncidentFileSize+1),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	result, err := store.InspectRecovery(name)

	if err != nil {
		t.Fatal(err)
	}

	if len(result.Candidates) != 1 {
		t.Fatal("oversized candidate missing")
	}

	if result.Candidates[0].Valid ||
		result.Candidates[0].Problem != "file_too_large" {
		t.Error("oversized recovery candidate accepted")
	}
}

func TestRecoveryScanRejectsTraversal(t *testing.T) {
	store, _ := newTestStore(t)

	_, err := store.InspectRecovery("../outside")

	if !errors.Is(err, ErrInvalidIncidentDirectory) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRecoveryScanClosedStore(t *testing.T) {
	store, _ := newTestStore(t)

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	_, err := store.InspectRecovery("unused")

	if !errors.Is(err, ErrStoreClosed) {
		t.Fatalf("unexpected error: %v", err)
	}
}
