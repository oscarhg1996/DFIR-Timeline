package incident

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRetentionKeepsLatestFive(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	for revision := uint64(2); revision <= 12; revision++ {
		input := testUpdateInput(record)

		input.Description = fmt.Sprintf(
			"Synthetic revision %d",
			revision,
		)

		updated, maintenance, err :=
			store.UpdateWithMaintenance(
				name,
				record.Revision,
				input,
			)

		if err != nil {
			t.Fatal(err)
		}

		if maintenance.Warning != "" {
			t.Fatal(maintenance.Warning)
		}

		if updated.Revision != revision {
			t.Fatal("incorrect revision")
		}

		expectedRetained := int(revision - 1)

		if expectedRetained > MaxRecoverySnapshots {
			expectedRetained = MaxRecoverySnapshots
		}

		if maintenance.Retained != expectedRetained {
			t.Fatal("incorrect retained snapshot count")
		}

		record = updated
	}

	entries, err := os.ReadDir(
		filepath.Join(directory, name, "recovery"),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != MaxRecoverySnapshots {
		t.Fatalf(
			"expected five snapshots, found %d",
			len(entries),
		)
	}

	for index, entry := range entries {
		expected := recoveryFilename(uint64(index + 7))

		if entry.Name() != expected {
			t.Errorf(
				"expected %s, found %s",
				expected,
				entry.Name(),
			)
		}
	}

	current, err := store.Load(name)

	if err != nil {
		t.Fatal(err)
	}

	if current.Revision != 12 {
		t.Error("authoritative incident changed")
	}
}

func TestRetentionPreservesUnrelatedFiles(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	paths := []string{
		filepath.Join(directory, name, "evidence", "test.txt"),
		filepath.Join(directory, name, "reports", "test.txt"),
		filepath.Join(directory, name, "recovery", "unrelated.txt"),
		filepath.Join(directory, name, "recovery", "revision-000100.json"),
		filepath.Join(directory, name, "preserved-original-test.json"),
	}

	original := []byte("Synthetic preserved material")

	for _, path := range paths {
		if err := os.WriteFile(path, original, 0600); err != nil {
			t.Fatal(err)
		}
	}

	for index := 0; index < 8; index++ {
		input := testUpdateInput(record)

		input.Description = fmt.Sprintf(
			"Synthetic update %d",
			index,
		)

		record, _, err = store.UpdateWithMaintenance(
			name,
			record.Revision,
			input,
		)

		if err != nil {
			t.Fatal(err)
		}
	}

	for _, path := range paths {
		data, err := os.ReadFile(path)

		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(data, original) {
			t.Error("protected file was modified")
		}
	}
}

func TestRetentionSuspendsForPendingSave(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	pendingPath := filepath.Join(
		directory,
		name,
		".pending-"+record.ID+".json",
	)

	pendingData := []byte("{interrupted save")

	if err := os.WriteFile(
		pendingPath,
		pendingData,
		0600,
	); err != nil {
		t.Fatal(err)
	}

	for index := 0; index < 7; index++ {
		input := testUpdateInput(record)
		input.Description = fmt.Sprintf("Update %d", index)

		updated, maintenance, err :=
			store.UpdateWithMaintenance(
				name,
				record.Revision,
				input,
			)

		if err != nil {
			t.Fatal(err)
		}

		if !maintenance.Skipped ||
			maintenance.Warning == "" ||
			maintenance.Removed != 0 {
			t.Fatal("pending save did not suspend cleanup")
		}

		record = updated
	}

	entries, err := os.ReadDir(
		filepath.Join(directory, name, "recovery"),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 7 {
		t.Error("snapshots were unexpectedly deleted")
	}

	after, err := os.ReadFile(pendingPath)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(after, pendingData) {
		t.Error("pending save was modified")
	}

	current, err := store.Load(name)

	if err != nil || current.Revision != 8 {
		t.Fatal("maintenance warning invalidated successful saves")
	}
}

func TestRetentionRejectsCorruptedCurrent(t *testing.T) {
	store, directory, name, _ :=
		recoveryTestIncident(t)

	current, err := store.Load(name)

	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		directory,
		name,
		"incident.json",
	)

	if err := os.WriteFile(
		path,
		[]byte("{invalid"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	store.mu.Lock()

	result := store.enforceRetentionLocked(
		name,
		current,
	)

	store.mu.Unlock()

	if !result.Skipped ||
		result.Warning == "" ||
		result.Removed != 0 {
		t.Error("invalid current record permitted cleanup")
	}

	if _, err := os.Stat(
		filepath.Join(
			directory,
			name,
			"recovery",
			recoveryFilename(1),
		),
	); err != nil {
		t.Fatal("recovery snapshot was not preserved")
	}
}

func TestRetentionDoesNotRunAfterRejectedSave(t *testing.T) {
	store, directory, name, original :=
		recoveryTestIncident(t)

	input := testUpdateInput(original)
	input.Title = "Stale update"

	_, maintenance, err :=
		store.UpdateWithMaintenance(name, 1, input)

	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("unexpected error: %v", err)
	}

	if maintenance.Removed != 0 {
		t.Error("rejected save triggered cleanup")
	}

	entries, err := os.ReadDir(
		filepath.Join(directory, name, "recovery"),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 {
		t.Error("rejected save changed recovery snapshots")
	}
}

func TestRetentionDoesNotRunAfterNoOp(t *testing.T) {
	store, _, name, _ :=
		recoveryTestIncident(t)

	current, err := store.Load(name)

	if err != nil {
		t.Fatal(err)
	}

	_, maintenance, err :=
		store.UpdateWithMaintenance(
			name,
			current.Revision,
			testUpdateInput(current),
		)

	if err != nil {
		t.Fatal(err)
	}

	if !maintenance.Skipped ||
		maintenance.Removed != 0 {
		t.Error("unchanged submission triggered cleanup")
	}
}

func TestRetentionAfterRestoration(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	for index := 0; index < 5; index++ {
		input := testUpdateInput(record)
		input.Description = fmt.Sprintf("Update %d", index)

		record, err = store.Update(
			name,
			record.Revision,
			input,
		)

		if err != nil {
			t.Fatal(err)
		}
	}

	restoreInput := recoveryRestoreInput(
		t,
		store,
		name,
		RecoverySnapshot,
	)

	restored, maintenance, err :=
		store.RestoreWithMaintenance(
			name,
			restoreInput,
		)

	if err != nil {
		t.Fatal(err)
	}

	if restored.Record.Revision != 7 {
		t.Error("incorrect restored revision")
	}

	if maintenance.Removed != 1 ||
		maintenance.Retained != 5 ||
		maintenance.Warning != "" {
		t.Error("incorrect restoration maintenance result")
	}

	if _, err := os.Stat(
		filepath.Join(
			directory,
			name,
			restored.PreservedOriginal,
		),
	); err != nil {
		t.Fatal("preserved original was removed")
	}

	entries, err := os.ReadDir(
		filepath.Join(directory, name, "recovery"),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 5 {
		t.Error("incorrect recovery retention count")
	}
}
