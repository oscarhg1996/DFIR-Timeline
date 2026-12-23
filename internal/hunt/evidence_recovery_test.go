package hunt

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestHuntRestoreRejectsCorruptedEvidence(t *testing.T) {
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

	record, err = store.AddActivity(
		record.ID,
		record.Revision,
		ActivityInput{
			Title:    "Historical evidence integrity",
			Category: "Network",
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	activity := record.Activities[len(record.Activities)-1]

	record, err = store.AttachEvidence(
		record.ID,
		record.Revision,
		activity.ID,
		"synthetic-results.csv",
		[]byte("original evidence"),
		nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	attachment := record.Activities[findActivity(record, activity.ID)].Evidence[0]

	targetRevision := record.Revision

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

	snapshots, err := store.ListRecovery(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	var target RecoverySnapshot

	for _, snapshot := range snapshots {
		if snapshot.Revision == targetRevision {
			target = snapshot
			break
		}
	}

	if !target.Valid {
		t.Fatal("historical snapshot unavailable")
	}

	path := filepath.Join(
		directory,
		record.ID,
		"evidence",
		evidenceFilename(attachment.ID),
	)

	if err := os.WriteFile(
		path,
		[]byte("modified evidence"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	_, err = store.RestoreRevision(
		record.ID,
		record.Revision,
		target.Revision,
		target.SHA256,
	)

	if !errors.Is(err, ErrEvidenceIntegrity) {
		t.Fatalf(
			"corrupted historical evidence accepted: %v",
			err,
		)
	}

	saved, err := store.Get(record.ID)

	if err != nil ||
		saved.Revision != record.Revision {
		t.Fatal("rejected restoration changed the hunt")
	}

	if len(saved.Activities[findActivity(saved, activity.ID)].Evidence) != 0 {
		t.Fatal("rejected restoration changed attachments")
	}
}
