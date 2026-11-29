package incident

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func recoveryRestoreInput(
	t *testing.T,
	store *Store,
	directory string,
	kind RecoveryKind,
) RestoreInput {
	t.Helper()

	inspection, err := store.InspectRecovery(directory)

	if err != nil {
		t.Fatal(err)
	}

	for _, candidate := range inspection.Candidates {
		if candidate.Valid && candidate.Kind == kind {
			return RestoreInput{
				Kind:           candidate.Kind,
				Filename:       candidate.Filename,
				SHA256:         candidate.SHA256,
				CurrentSHA256:  inspection.Current.SHA256,
				CurrentProblem: inspection.Current.Problem,
			}
		}
	}

	t.Fatal("valid recovery candidate missing")

	return RestoreInput{}
}

func recoveryTestIncident(
	t *testing.T,
) (*Store, string, string, Incident) {
	t.Helper()

	store, directory := newTestStore(t)

	original := testIncident(t)

	name, err := store.Create(original)

	if err != nil {
		t.Fatal(err)
	}

	input := testUpdateInput(original)
	input.Title = "Second Revision"

	if _, err := store.Update(name, 1, input); err != nil {
		t.Fatal(err)
	}

	return store, directory, name, original
}

func TestRestoreCorruptedIncident(t *testing.T) {
	store, directory, name, original :=
		recoveryTestIncident(t)

	path := filepath.Join(
		directory,
		name,
		"incident.json",
	)

	damaged := []byte("{corrupted incident record")

	if err := os.WriteFile(path, damaged, 0600); err != nil {
		t.Fatal(err)
	}

	input := recoveryRestoreInput(
		t,
		store,
		name,
		RecoverySnapshot,
	)

	result, err := store.Restore(name, input)

	if err != nil {
		t.Fatal(err)
	}

	if result.SourceRevision != 1 ||
		result.Record.Revision != 2 ||
		result.Record.Metadata != original.Metadata {
		t.Error("incorrect restored incident")
	}

	if result.PreservedOriginal == "" {
		t.Fatal("original file was not preserved")
	}

	preserved, err := os.ReadFile(
		filepath.Join(
			directory,
			name,
			result.PreservedOriginal,
		),
	)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(damaged, preserved) {
		t.Error("original bytes were not preserved")
	}

	restored, err := store.Load(name)

	if err != nil {
		t.Fatal(err)
	}

	if restored.Revision != result.Record.Revision ||
		restored.Metadata != original.Metadata {
		t.Error("restoration was not persisted")
	}
}

func TestRestoreUsesHighestDiscoveredRevision(t *testing.T) {
	store, directory, name, original :=
		recoveryTestIncident(t)

	pending := original
	pending.Revision = 5
	pending.Metadata.Title = "Uncommitted Revision"

	filename := ".pending-" + original.ID + ".json"

	pendingPath := filepath.Join(
		directory,
		name,
		filename,
	)

	pendingData := writeRecoveryFixture(
		t,
		pendingPath,
		pending,
	)

	input := recoveryRestoreInput(
		t,
		store,
		name,
		RecoverySnapshot,
	)

	result, err := store.Restore(name, input)

	if err != nil {
		t.Fatal(err)
	}

	if result.Record.Revision != 6 {
		t.Error("restoration did not exceed highest revision")
	}

	if result.SourceRevision != 1 {
		t.Error("incorrect recovery source")
	}

	after, err := os.ReadFile(pendingPath)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(pendingData, after) {
		t.Error("uncommitted file was modified")
	}
}

func TestRestoreMissingCurrent(t *testing.T) {
	store, directory, name, original :=
		recoveryTestIncident(t)

	if err := os.Remove(
		filepath.Join(directory, name, "incident.json"),
	); err != nil {
		t.Fatal(err)
	}

	input := recoveryRestoreInput(
		t,
		store,
		name,
		RecoverySnapshot,
	)

	result, err := store.Restore(name, input)

	if err != nil {
		t.Fatal(err)
	}

	if result.PreservedOriginal != "" {
		t.Error("unexpected preserved original")
	}

	if result.Record.Metadata != original.Metadata {
		t.Error("incorrect restored metadata")
	}

	if _, err := store.Load(name); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreRejectsChangedCandidate(t *testing.T) {
	store, directory, name, original :=
		recoveryTestIncident(t)

	input := recoveryRestoreInput(
		t,
		store,
		name,
		RecoverySnapshot,
	)

	original.Metadata.Description = "Changed recovery data"

	writeRecoveryFixture(
		t,
		filepath.Join(
			directory,
			name,
			"recovery",
			input.Filename,
		),
		original,
	)

	_, err := store.Restore(name, input)

	if !errors.Is(err, ErrRecoveryCandidateChanged) {
		t.Fatalf("unexpected error: %v", err)
	}

	current, err := store.Load(name)

	if err != nil {
		t.Fatal(err)
	}

	if current.Revision != 2 {
		t.Error("rejected restoration changed current record")
	}
}

func TestRestoreRejectsChangedCurrent(t *testing.T) {
	store, _, name, original :=
		recoveryTestIncident(t)

	input := recoveryRestoreInput(
		t,
		store,
		name,
		RecoverySnapshot,
	)

	update := testUpdateInput(original)
	update.Title = "Newer Committed Revision"

	if _, err := store.Update(name, 2, update); err != nil {
		t.Fatal(err)
	}

	_, err := store.Restore(name, input)

	if !errors.Is(err, ErrRecoveryCurrentChanged) {
		t.Fatalf("unexpected error: %v", err)
	}

	current, err := store.Load(name)

	if err != nil {
		t.Fatal(err)
	}

	if current.Revision != 3 {
		t.Error("newer committed revision was overwritten")
	}
}

func TestRestorePreservesEvidenceAndReports(t *testing.T) {
	store, directory, name, _ :=
		recoveryTestIncident(t)

	paths := []string{
		filepath.Join(directory, name, "evidence", "test.txt"),
		filepath.Join(directory, name, "reports", "test.txt"),
	}

	original := []byte("Synthetic investigation material")

	for _, path := range paths {
		if err := os.WriteFile(path, original, 0600); err != nil {
			t.Fatal(err)
		}
	}

	input := recoveryRestoreInput(
		t,
		store,
		name,
		RecoverySnapshot,
	)

	if _, err := store.Restore(name, input); err != nil {
		t.Fatal(err)
	}

	for _, path := range paths {
		after, err := os.ReadFile(path)

		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(original, after) {
			t.Error("restoration changed supporting material")
		}
	}
}

func TestRestoreRejectsMissingCandidate(t *testing.T) {
	store, _, name, _ :=
		recoveryTestIncident(t)

	input := recoveryRestoreInput(
		t,
		store,
		name,
		RecoverySnapshot,
	)

	input.Filename = "revision-999999.json"

	_, err := store.Restore(name, input)

	if !errors.Is(err, ErrRecoveryCandidateNotFound) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRestoreRejectsTraversal(t *testing.T) {
	store, _ := newTestStore(t)

	_, err := store.Restore(
		"../outside",
		RestoreInput{},
	)

	if !errors.Is(err, ErrInvalidIncidentDirectory) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRestoreClosedStore(t *testing.T) {
	store, _ := newTestStore(t)

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	_, err := store.Restore(
		"unused",
		RestoreInput{},
	)

	if !errors.Is(err, ErrStoreClosed) {
		t.Fatalf("unexpected error: %v", err)
	}
}
