package incident

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func duplicateUpdateFixture(
	t *testing.T,
) (*Store, string, string, Incident, VersionedIncident) {
	t.Helper()

	store, directory := newTestStore(t)

	first := testIncident(t)
	second := testIncident(t)

	second.Metadata.Title = "Second Investigation"
	second.Metadata.CaseNumber = "TEST-002"

	if _, err := store.Create(first); err != nil {
		t.Fatal(err)
	}

	name, err := store.Create(second)
	if err != nil {
		t.Fatal(err)
	}

	loaded, err := store.LoadVersioned(name)
	if err != nil {
		t.Fatal(err)
	}

	return store, directory, name, first, loaded
}

func TestUpdateConflictDuplicateTitle(t *testing.T) {
	store, directory, name, first, loaded :=
		duplicateUpdateFixture(t)

	input := testUpdateInput(loaded.Record)
	input.Title = strings.ToLower(first.Metadata.Title)

	_, maintenance, err := store.UpdateVersioned(
		name,
		loaded.Record.Revision,
		loaded.VersionToken,
		input,
	)

	var conflict *DuplicateError

	if !errors.As(err, &conflict) {
		t.Fatalf("expected duplicate warning: %v", err)
	}

	if len(conflict.Matches) != 1 ||
		!conflict.Matches[0].TitleMatches ||
		conflict.Matches[0].CaseNumberMatches ||
		conflict.SuggestedTitle == "" {
		t.Fatal("incorrect duplicate warning")
	}

	if maintenance.Removed != 0 {
		t.Error("rejected update triggered maintenance")
	}

	current, err := store.LoadVersioned(name)
	if err != nil {
		t.Fatal(err)
	}

	if current.VersionToken != loaded.VersionToken {
		t.Error("duplicate warning modified incident")
	}

	entries, err := os.ReadDir(
		filepath.Join(directory, name, "recovery"),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Error("rejected update created recovery snapshots")
	}
}

func TestUpdateConflictDuplicateCaseNumber(t *testing.T) {
	store, _, name, first, loaded :=
		duplicateUpdateFixture(t)

	input := testUpdateInput(loaded.Record)
	input.CaseNumber = first.Metadata.CaseNumber

	_, _, err := store.UpdateVersioned(
		name,
		loaded.Record.Revision,
		loaded.VersionToken,
		input,
	)

	var conflict *DuplicateError

	if !errors.As(err, &conflict) {
		t.Fatalf("expected duplicate warning: %v", err)
	}

	if len(conflict.Matches) != 1 ||
		conflict.Matches[0].TitleMatches ||
		!conflict.Matches[0].CaseNumberMatches {
		t.Fatal("incorrect conflict classification")
	}

	if conflict.SuggestedTitle != "" {
		t.Error("title suggestion cannot resolve case number conflict")
	}
}

func TestUpdateConflictAcceptsSuggestedTitle(t *testing.T) {
	store, _, name, first, loaded :=
		duplicateUpdateFixture(t)

	input := testUpdateInput(loaded.Record)
	input.Title = first.Metadata.Title

	_, _, err := store.UpdateVersioned(
		name, loaded.Record.Revision,
		loaded.VersionToken, input,
	)

	var conflict *DuplicateError

	if !errors.As(err, &conflict) {
		t.Fatalf("expected duplicate warning: %v", err)
	}

	input.Title = conflict.SuggestedTitle

	updated, _, err := store.UpdateVersioned(
		name, loaded.Record.Revision,
		loaded.VersionToken, input,
	)

	if err != nil {
		t.Fatal(err)
	}

	if updated.Record.Metadata.Title != input.Title ||
		updated.Record.Revision != loaded.Record.Revision+1 {
		t.Error("suggested title was not persisted")
	}
}

func TestUpdateConflictExplicitApproval(t *testing.T) {
	store, _, name, first, loaded :=
		duplicateUpdateFixture(t)

	input := testUpdateInput(loaded.Record)
	input.Title = first.Metadata.Title
	input.CaseNumber = first.Metadata.CaseNumber

	updated, _, err := store.UpdateVersionedWithApproval(
		name, loaded.Record.Revision,
		loaded.VersionToken, input, true,
	)

	if err != nil {
		t.Fatal(err)
	}

	if updated.Record.Metadata.Title != first.Metadata.Title ||
		updated.Record.Metadata.CaseNumber != first.Metadata.CaseNumber {
		t.Error("approved duplicate was not persisted")
	}
}

func TestUpdateConflictExistingDuplicateAllowed(t *testing.T) {
	store, _ := newTestStore(t)

	first := testIncident(t)
	second := testIncident(t)

	if _, err := store.Create(first); err != nil {
		t.Fatal(err)
	}

	name, err := store.CreateSeparate(second)
	if err != nil {
		t.Fatal(err)
	}

	loaded, err := store.LoadVersioned(name)
	if err != nil {
		t.Fatal(err)
	}

	input := testUpdateInput(loaded.Record)
	input.Description = "Additional findings"

	updated, _, err := store.UpdateVersioned(
		name, loaded.Record.Revision,
		loaded.VersionToken, input,
	)

	if err != nil {
		t.Fatal(err)
	}

	if updated.Record.Metadata.Description != input.Description {
		t.Error("ordinary update was not persisted")
	}
}

func TestUpdateConflictApprovalDoesNotBypassVersion(t *testing.T) {
	store, _, name, first, loaded :=
		duplicateUpdateFixture(t)

	input := testUpdateInput(loaded.Record)
	input.Title = first.Metadata.Title

	_, _, err := store.UpdateVersionedWithApproval(
		name, loaded.Record.Revision,
		strings.Repeat("0", 64), input, true,
	)

	if !errors.Is(err, ErrRecordVersionConflict) {
		t.Fatalf("incorrect version rejection: %v", err)
	}
}

func TestUpdateConflictApprovalDoesNotBypassRevision(t *testing.T) {
	store, _, name, first, loaded :=
		duplicateUpdateFixture(t)

	input := testUpdateInput(loaded.Record)
	input.Title = first.Metadata.Title

	_, _, err := store.UpdateVersionedWithApproval(
		name, loaded.Record.Revision+1,
		loaded.VersionToken, input, true,
	)

	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("incorrect revision rejection: %v", err)
	}
}

func TestUpdateConflictLegacyUpdateChecksDuplicates(t *testing.T) {
	store, _, name, first, loaded :=
		duplicateUpdateFixture(t)

	input := testUpdateInput(loaded.Record)
	input.Title = first.Metadata.Title

	_, err := store.Update(
		name, loaded.Record.Revision, input,
	)

	if !errors.Is(err, ErrDuplicateIncident) {
		t.Fatalf("duplicate was not rejected: %v", err)
	}
}

func TestUpdateConflictUniqueTitleAllowed(t *testing.T) {
	store, _, name, _, loaded :=
		duplicateUpdateFixture(t)

	input := testUpdateInput(loaded.Record)
	input.Title = "Unique Investigation Title"

	updated, _, err := store.UpdateVersioned(
		name, loaded.Record.Revision,
		loaded.VersionToken, input,
	)

	if err != nil {
		t.Fatal(err)
	}

	if updated.Record.Metadata.Title != input.Title {
		t.Error("unique title was not persisted")
	}
}
