package hunt

import (
	"errors"
	"fmt"
	"testing"
)

func TestHuntRecoveryLifecycle(t *testing.T) {
	store, err := OpenStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	defer store.Close()

	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	for index := 0; index < 7; index++ {
		record.Metadata.Title =
			fmt.Sprintf("Revision test %d", index)

		record, err = store.Update(record)

		if err != nil {
			t.Fatal(err)
		}
	}

	snapshots, err := store.ListRecovery(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	if len(snapshots) != MaxRecoverySnapshots {
		t.Fatalf(
			"expected %d snapshots, got %d",
			MaxRecoverySnapshots,
			len(snapshots),
		)
	}

	for _, snapshot := range snapshots {
		if !snapshot.Valid ||
			snapshot.Revision >= record.Revision {
			t.Fatal("invalid retained snapshot")
		}
	}

	target := snapshots[2]
	previousRevision := record.Revision

	restored, err := store.RestoreRevision(
		record.ID,
		previousRevision,
		target.Revision,
		target.SHA256,
	)

	if err != nil {
		t.Fatal(err)
	}

	if restored.Revision != previousRevision+1 {
		t.Fatal("restoration did not advance revision")
	}

	if restored.Metadata.Title == record.Metadata.Title {
		t.Fatal("historical content was not restored")
	}

	audit, err := store.ListAudit(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	if len(audit) != 9 {
		t.Fatalf("unexpected audit entry count: %d", len(audit))
	}

	last := audit[len(audit)-1]

	if last.Action != "revision_restored" ||
		last.RestoredFrom != target.Revision ||
		last.Revision != restored.Revision {
		t.Fatal("incorrect restoration audit entry")
	}

	_, err = store.RestoreRevision(
		record.ID,
		previousRevision,
		target.Revision,
		target.SHA256,
	)

	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("stale restoration accepted: %v", err)
	}
}

func TestHuntRecoveryRejectsWrongDigest(t *testing.T) {
	store, err := OpenStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	defer store.Close()

	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	record.Metadata.Title = "Updated hunt"

	updated, err := store.Update(record)

	if err != nil {
		t.Fatal(err)
	}

	_, err = store.RestoreRevision(
		record.ID,
		updated.Revision,
		record.Revision,
		"incorrect-digest",
	)

	if !errors.Is(err, ErrRecoveryConflict) {
		t.Fatalf("unexpected restoration result: %v", err)
	}

	saved, err := store.Get(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	if saved.Revision != updated.Revision {
		t.Fatal("rejected restoration modified the hunt")
	}
}

func TestHuntAuditActivityChanges(t *testing.T) {
	store, err := OpenStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	defer store.Close()

	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	input := ActivityInput{
		Title:    "Synthetic network review",
		Category: "Network",
		Query:    "Synthetic query",
	}

	updated, err := store.AddActivity(
		record.ID, record.Revision, input,
	)

	if err != nil {
		t.Fatal(err)
	}

	activity := updated.Activities[len(updated.Activities)-1]

	input.Status = ActivityCompleted
	input.Disposition = DispositionNoMatches

	updated, err = store.UpdateActivity(
		updated.ID,
		updated.Revision,
		activity.ID,
		input,
	)

	if err != nil {
		t.Fatal(err)
	}

	audit, err := store.ListAudit(updated.ID)

	if err != nil {
		t.Fatal(err)
	}

	if len(audit) != 3 {
		t.Fatal("unexpected audit history length")
	}

	if audit[1].Action != "activity_created" ||
		audit[2].Action != "activity_completed" ||
		audit[2].ActivityID != activity.ID {
		t.Fatal("incorrect activity audit history")
	}
}
