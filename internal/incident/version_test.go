package incident

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionTokenDeterministic(t *testing.T) {
	record := testIncident(t)

	first, err := RecordVersion(record)

	if err != nil {
		t.Fatal(err)
	}

	second, err := RecordVersion(record)

	if err != nil {
		t.Fatal(err)
	}

	if first != second || len(first) != 64 {
		t.Error("invalid deterministic version token")
	}
}

func TestVersionTokenChangesWithContent(t *testing.T) {
	record := testIncident(t)

	first, err := RecordVersion(record)

	if err != nil {
		t.Fatal(err)
	}

	record.Metadata.Title = "Changed Investigation"

	second, err := RecordVersion(record)

	if err != nil {
		t.Fatal(err)
	}

	if first == second {
		t.Error("changed record retained previous version token")
	}
}

func TestVersionRejectsInvalidRecord(t *testing.T) {
	record := testIncident(t)
	record.Revision = 0

	_, err := RecordVersion(record)

	if !errors.Is(err, ErrInvalidRevision) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVersionedUpdate(t *testing.T) {
	store, _ := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	loaded, err := store.LoadVersioned(name)

	if err != nil {
		t.Fatal(err)
	}

	input := testUpdateInput(loaded.Record)
	input.Title = "Updated Investigation"

	updated, maintenance, err :=
		store.UpdateVersioned(
			name,
			loaded.Record.Revision,
			loaded.VersionToken,
			input,
		)

	if err != nil {
		t.Fatal(err)
	}

	if maintenance.Warning != "" {
		t.Fatal(maintenance.Warning)
	}

	if updated.Record.Revision != 2 {
		t.Error("incorrect updated revision")
	}

	if updated.VersionToken == loaded.VersionToken {
		t.Error("version token was not updated")
	}

	restored, err := store.LoadVersioned(name)

	if err != nil {
		t.Fatal(err)
	}

	if restored.VersionToken != updated.VersionToken {
		t.Error("persisted version token differs")
	}
}

func TestVersionedUpdateRejectsInvalidToken(t *testing.T) {
	store, _, name, _ := recoveryTestIncident(t)

	loaded, err := store.LoadVersioned(name)

	if err != nil {
		t.Fatal(err)
	}

	input := testUpdateInput(loaded.Record)
	input.Title = "Stale Change"

	for _, token := range []string{
		"",
		"invalid",
		strings.Repeat("0", 64),
	} {
		_, maintenance, err :=
			store.UpdateVersioned(
				name,
				loaded.Record.Revision,
				token,
				input,
			)

		if !errors.Is(err, ErrRecordVersionConflict) {
			t.Fatalf("unexpected error: %v", err)
		}

		if maintenance.Removed != 0 {
			t.Error("rejected request triggered cleanup")
		}
	}

	current, err := store.LoadVersioned(name)

	if err != nil {
		t.Fatal(err)
	}

	if current.VersionToken != loaded.VersionToken {
		t.Error("rejected request modified incident")
	}
}

func TestVersionedUpdateRejectsStaleRevision(t *testing.T) {
	store, _, name, _ := recoveryTestIncident(t)

	loaded, err := store.LoadVersioned(name)

	if err != nil {
		t.Fatal(err)
	}

	_, _, err = store.UpdateVersioned(
		name,
		1,
		loaded.VersionToken,
		testUpdateInput(loaded.Record),
	)

	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVersionedUpdateRejectsPreRecoveryState(t *testing.T) {
	store, directory, name, _ :=
		recoveryTestIncident(t)

	stale, err := store.LoadVersioned(name)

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
		[]byte("{corrupted incident"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	restoreInput := recoveryRestoreInput(
		t,
		store,
		name,
		RecoverySnapshot,
	)

	restored, err := store.Restore(name, restoreInput)

	if err != nil {
		t.Fatal(err)
	}

	if restored.Record.Revision != stale.Record.Revision {
		t.Fatal("test did not reproduce revision reuse")
	}

	input := testUpdateInput(stale.Record)
	input.Title = "Outdated Browser Modification"

	_, _, err = store.UpdateVersioned(
		name,
		stale.Record.Revision,
		stale.VersionToken,
		input,
	)

	if !errors.Is(err, ErrRecordVersionConflict) {
		t.Fatalf("stale update was not rejected: %v", err)
	}

	current, err := store.LoadVersioned(name)

	if err != nil {
		t.Fatal(err)
	}

	if current.Record.Metadata != restored.Record.Metadata {
		t.Error("stale request overwrote restored investigation")
	}

	if current.VersionToken == stale.VersionToken {
		t.Error("restoration retained outdated version token")
	}
}

func TestVersionedUpdateNoChanges(t *testing.T) {
	store, _, name, _ := recoveryTestIncident(t)

	loaded, err := store.LoadVersioned(name)

	if err != nil {
		t.Fatal(err)
	}

	updated, maintenance, err :=
		store.UpdateVersioned(
			name,
			loaded.Record.Revision,
			loaded.VersionToken,
			testUpdateInput(loaded.Record),
		)

	if err != nil {
		t.Fatal(err)
	}

	if updated.VersionToken != loaded.VersionToken ||
		updated.Record.Revision != loaded.Record.Revision {
		t.Error("unchanged record produced a new version")
	}

	if !maintenance.Skipped {
		t.Error("unchanged record triggered maintenance")
	}
}

func TestVersionedClosedStore(t *testing.T) {
	store, _ := newTestStore(t)

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	_, err := store.LoadVersioned("unused")

	if !errors.Is(err, ErrStoreClosed) {
		t.Fatalf("unexpected error: %v", err)
	}

	_, _, err = store.UpdateVersioned(
		"unused",
		1,
		"",
		UpdateInput{},
	)

	if !errors.Is(err, ErrStoreClosed) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVersionedRejectsTraversal(t *testing.T) {
	store, _ := newTestStore(t)

	_, err := store.LoadVersioned("../outside")

	if !errors.Is(err, ErrInvalidIncidentDirectory) {
		t.Fatalf("unexpected error: %v", err)
	}

	_, _, err = store.UpdateVersioned(
		"../outside",
		1,
		"",
		UpdateInput{},
	)

	if !errors.Is(err, ErrInvalidIncidentDirectory) {
		t.Fatalf("unexpected error: %v", err)
	}
}
