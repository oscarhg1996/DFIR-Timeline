package incident

import (
	"errors"
	"testing"
)

func updateApprovalFixture(
	t *testing.T,
) (*Store, Incident, UpdateInput, string, string) {
	t.Helper()

	store, current, _ := updateByIDFixture(t)

	other := testIncident(t)
	other.Metadata.Title = "Duplicate Approval Target"
	other.Metadata.CaseNumber = "TARGET-001"

	if _, err := store.Create(other); err != nil {
		t.Fatal(err)
	}

	input := editableIncidentFields(current)
	input.Title = other.Metadata.Title
	input.CaseNumber = other.Metadata.CaseNumber

	version := requireRecordVersion(t, current)

	_, _, err := store.UpdateByID(
		current.ID,
		current.Revision,
		version,
		input,
	)

	var duplicate *DuplicateError

	if !errors.As(err, &duplicate) {
		t.Fatalf("expected duplicate conflict: %v", err)
	}

	if len(duplicate.Fingerprint) != 64 ||
		len(duplicate.Matches) != 1 {
		t.Fatal("invalid duplicate approval response")
	}

	return store, current, input, version,
		duplicate.Fingerprint
}

func TestUpdateApprovalSuccess(t *testing.T) {
	store, current, input, version, fingerprint :=
		updateApprovalFixture(t)

	result, maintenance, err :=
		store.UpdateByIDWithApproval(
			current.ID,
			current.Revision,
			version,
			input,
			fingerprint,
		)

	if err != nil {
		t.Fatal(err)
	}

	if result.Record.Revision != current.Revision+1 ||
		result.Record.Metadata.Title != input.Title ||
		result.Record.Metadata.CaseNumber != input.CaseNumber {
		t.Fatal("approved update was not persisted")
	}

	if maintenance.Warning != "" {
		t.Fatal(maintenance.Warning)
	}

	saved, err := store.LoadByID(current.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.VersionToken != result.VersionToken {
		t.Fatal("persisted version differs")
	}
}

func TestUpdateApprovalRejectsWrongFingerprint(t *testing.T) {
	store, current, input, version, _ :=
		updateApprovalFixture(t)

	_, _, err := store.UpdateByIDWithApproval(
		current.ID,
		current.Revision,
		version,
		input,
		"incorrect",
	)

	if !errors.Is(err, ErrDuplicateIncident) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateApprovalRejectsChangedSubmission(t *testing.T) {
	store, current, input, version, fingerprint :=
		updateApprovalFixture(t)

	input.Description = "Unreviewed changes"

	_, _, err := store.UpdateByIDWithApproval(
		current.ID,
		current.Revision,
		version,
		input,
		fingerprint,
	)

	if !errors.Is(err, ErrDuplicateIncident) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateApprovalRejectsNewConflict(t *testing.T) {
	store, current, input, version, fingerprint :=
		updateApprovalFixture(t)

	other := testIncident(t)
	other.Metadata.Title = input.Title
	other.Metadata.CaseNumber = input.CaseNumber

	if _, err := store.CreateSeparate(other); err != nil {
		t.Fatal(err)
	}

	_, _, err := store.UpdateByIDWithApproval(
		current.ID,
		current.Revision,
		version,
		input,
		fingerprint,
	)

	if !errors.Is(err, ErrDuplicateIncident) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateApprovalRejectsReplay(t *testing.T) {
	store, current, input, version, fingerprint :=
		updateApprovalFixture(t)

	_, _, err := store.UpdateByIDWithApproval(
		current.ID,
		current.Revision,
		version,
		input,
		fingerprint,
	)

	if err != nil {
		t.Fatal(err)
	}

	_, _, err = store.UpdateByIDWithApproval(
		current.ID,
		current.Revision,
		version,
		input,
		fingerprint,
	)

	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateApprovalRejectsChangedVersion(t *testing.T) {
	store, current, input, version, fingerprint :=
		updateApprovalFixture(t)

	intermediate := editableIncidentFields(current)
	intermediate.Description = "Intermediate modification"

	updated, _, err := store.UpdateByID(
		current.ID,
		current.Revision,
		version,
		intermediate,
	)

	if err != nil {
		t.Fatal(err)
	}

	_, _, err = store.UpdateByIDWithApproval(
		current.ID,
		updated.Record.Revision,
		updated.VersionToken,
		input,
		fingerprint,
	)

	if !errors.Is(err, ErrDuplicateIncident) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateApprovalRejectsUnnecessaryApproval(t *testing.T) {
	store, current, _, version, fingerprint :=
		updateApprovalFixture(t)

	input := editableIncidentFields(current)
	input.Description = "Non-conflicting update"

	_, _, err := store.UpdateByIDWithApproval(
		current.ID,
		current.Revision,
		version,
		input,
		fingerprint,
	)

	if !errors.Is(err, ErrDuplicateIncident) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateApprovalRejectsUnchangedSubmission(t *testing.T) {
	store, current, _, version, fingerprint :=
		updateApprovalFixture(t)

	_, _, err := store.UpdateByIDWithApproval(
		current.ID,
		current.Revision,
		version,
		editableIncidentFields(current),
		fingerprint,
	)

	if !errors.Is(err, ErrDuplicateIncident) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateApprovalRejectsCreationFingerprint(t *testing.T) {
	store, current, input, version, _ :=
		updateApprovalFixture(t)

	_, _, err := store.UpdateByID(
		current.ID,
		current.Revision,
		version,
		input,
	)

	var duplicate *DuplicateError

	if !errors.As(err, &duplicate) {
		t.Fatal("expected duplicate conflict")
	}

	proposed := current
	proposed.Metadata.Title = input.Title
	proposed.Metadata.CaseNumber = input.CaseNumber

	creationFingerprint, err := DuplicateFingerprint(
		proposed,
		duplicate.Matches,
	)

	if err != nil {
		t.Fatal(err)
	}

	_, _, err = store.UpdateByIDWithApproval(
		current.ID,
		current.Revision,
		version,
		input,
		creationFingerprint,
	)

	if !errors.Is(err, ErrDuplicateIncident) {
		t.Fatalf("creation approval was accepted: %v", err)
	}
}
