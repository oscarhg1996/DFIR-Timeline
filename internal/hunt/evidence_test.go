package hunt

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestHuntEvidenceLifecycle(t *testing.T) {
	directory := t.TempDir()

	store, err := OpenStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	defer store.Close()

	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	input := ActivityInput{
		Title:         "Network evidence test",
		Category:      "Network",
		QueryLanguage: "KQL",
		Query:         "DeviceNetworkEvents",
	}

	record, err = store.AddActivity(
		record.ID, record.Revision, input,
	)

	if err != nil {
		t.Fatal(err)
	}

	activity := record.Activities[len(record.Activities)-1]

	data := []byte("Timestamp,RemoteIP\n2026-12-23,192.0.2.10\n")

	record, err = store.AttachEvidence(
		record.ID,
		record.Revision,
		activity.ID,
		"query-results.csv",
		data,
		nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	index := findActivity(record, activity.ID)

	attachments := record.Activities[index].Evidence

	if len(attachments) != 1 {
		t.Fatal("evidence association missing")
	}

	attachment := attachments[0]

	if attachment.SHA256 != evidenceDigest(data) ||
		attachment.Size != int64(len(data)) {

		t.Fatal("incorrect evidence metadata")
	}

	verified, copied, err := store.ReadEvidence(
		record.ID,
		record.Revision,
		activity.ID,
		attachment.ID,
	)

	if err != nil ||
		verified.ID != attachment.ID ||
		!bytes.Equal(data, copied) {

		t.Fatalf("evidence verification failed: %v", err)
	}

	input.Status = ActivityCompleted
	input.Findings = "Synthetic investigation findings."

	record, err = store.UpdateActivity(
		record.ID,
		record.Revision,
		activity.ID,
		input,
	)

	if err != nil {
		t.Fatal(err)
	}

	index = findActivity(record, activity.ID)

	if len(record.Activities[index].Evidence) != 1 {
		t.Fatal("activity edit removed evidence")
	}

	attachedRevision := record.Revision

	record, err = store.RemoveEvidence(
		record.ID,
		record.Revision,
		activity.ID,
		attachment.ID,
		nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	index = findActivity(record, activity.ID)

	if len(record.Activities[index].Evidence) != 0 {
		t.Fatal("evidence association was not removed")
	}

	_, _, err = store.ReadEvidence(
		record.ID,
		record.Revision,
		activity.ID,
		attachment.ID,
	)

	if !errors.Is(err, ErrEvidenceNotFound) {
		t.Fatalf("removed association remains accessible: %v", err)
	}

	storedPath := filepath.Join(
		directory,
		record.ID,
		"evidence",
		evidenceFilename(attachment.ID),
	)

	physical, err := os.ReadFile(storedPath)

	if err != nil || !bytes.Equal(data, physical) {
		t.Fatal("physical evidence was not preserved")
	}

	snapshots, err := store.ListRecovery(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	var target RecoverySnapshot

	for _, snapshot := range snapshots {
		if snapshot.Revision == attachedRevision {
			target = snapshot
			break
		}
	}

	if !target.Valid {
		t.Fatal("attachment recovery revision unavailable")
	}

	record, err = store.RestoreRevision(
		record.ID,
		record.Revision,
		target.Revision,
		target.SHA256,
	)

	if err != nil {
		t.Fatal(err)
	}

	_, copied, err = store.ReadEvidence(
		record.ID,
		record.Revision,
		activity.ID,
		attachment.ID,
	)

	if err != nil || !bytes.Equal(data, copied) {
		t.Fatalf("restored evidence unavailable: %v", err)
	}

	// Modify the underlying file without changing its size.
	modified := bytes.Clone(data)
	modified[0] ^= 1

	if err := os.WriteFile(
		storedPath, modified, 0600,
	); err != nil {
		t.Fatal(err)
	}

	_, _, err = store.ReadEvidence(
		record.ID,
		record.Revision,
		activity.ID,
		attachment.ID,
	)

	if !errors.Is(err, ErrEvidenceIntegrity) {
		t.Fatalf("modified evidence accepted: %v", err)
	}

	audit, err := store.ListAudit(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	actions := make(map[string]bool)

	for _, entry := range audit {
		actions[entry.Action] = true
	}

	for _, required := range []string{
		"evidence_attached",
		"evidence_removed",
		"revision_restored",
	} {
		if !actions[required] {
			t.Fatalf("audit action missing: %s", required)
		}
	}
}

func TestHuntEvidenceRejectsInvalidInput(t *testing.T) {
	store, err := OpenStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	defer store.Close()

	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	record, err = store.AddActivity(
		record.ID,
		record.Revision,
		ActivityInput{
			Title:    "Evidence validation",
			Category: "File",
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	activity := record.Activities[len(record.Activities)-1]

	for _, name := range []string{
		"../outside.txt",
		`..\outside.txt`,
		"",
	} {
		_, err := store.AttachEvidence(
			record.ID,
			record.Revision,
			activity.ID,
			name,
			[]byte("test"),
			nil,
		)

		if !errors.Is(err, ErrInvalidEvidence) {
			t.Fatalf("invalid filename accepted: %q", name)
		}
	}

	_, err = store.AttachEvidence(
		record.ID,
		record.Revision,
		activity.ID,
		"oversized.bin",
		make([]byte, MaxEvidenceSize+1),
		nil,
	)

	if !errors.Is(err, ErrEvidenceTooLarge) {
		t.Fatalf("oversized evidence accepted: %v", err)
	}

	_, err = store.AttachEvidence(
		record.ID,
		record.Revision+1,
		activity.ID,
		"stale.csv",
		[]byte("test"),
		nil,
	)

	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("stale attachment accepted: %v", err)
	}

	saved, err := store.Get(record.ID)

	if err != nil || saved.Revision != record.Revision {
		t.Fatal("rejected evidence changed investigation")
	}
}

func TestHuntEvidenceCommitGuard(t *testing.T) {
	store, err := OpenStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	defer store.Close()

	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	record, err = store.AddActivity(
		record.ID,
		record.Revision,
		ActivityInput{
			Title:    "Session guard test",
			Category: "Network",
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	activity := record.Activities[len(record.Activities)-1]

	rejected := errors.New("authorization expired")

	_, err = store.AttachEvidence(
		record.ID,
		record.Revision,
		activity.ID,
		"guard-test.csv",
		[]byte("test data"),
		func(commit func() error) error {
			return rejected
		},
	)

	if !errors.Is(err, rejected) {
		t.Fatalf("commit guard failure ignored: %v", err)
	}

	saved, err := store.Get(record.ID)

	if err != nil ||
		saved.Revision != record.Revision {

		t.Fatal("rejected commit modified the investigation")
	}

	index := findActivity(saved, activity.ID)

	if len(saved.Activities[index].Evidence) != 0 {
		t.Fatal("unauthorized evidence association persisted")
	}
}
