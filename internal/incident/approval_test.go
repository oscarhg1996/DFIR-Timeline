package incident

import (
	"errors"
	"testing"
)

func approvalFixture(
	t *testing.T,
) (*Store, Incident, string) {
	t.Helper()

	store, _ := newTestStore(t)

	first := testIncident(t)
	candidate := testIncident(t)

	if _, err := store.Create(first); err != nil {
		t.Fatal(err)
	}

	matches := FindDuplicates(
		candidate,
		[]Incident{first},
	)

	fingerprint, err := DuplicateFingerprint(
		candidate, matches,
	)

	if err != nil {
		t.Fatal(err)
	}

	return store, candidate, fingerprint
}

func TestApprovalAcceptsMatchingConflict(t *testing.T) {
	store, candidate, fingerprint :=
		approvalFixture(t)

	name, err := store.CreateWithApproval(
		candidate, fingerprint,
	)

	if err != nil {
		t.Fatal(err)
	}

	saved, err := store.Load(name)
	if err != nil {
		t.Fatal(err)
	}

	if saved.ID != candidate.ID {
		t.Fatal("incorrect incident persisted")
	}

	records, err := store.List()
	if err != nil || len(records) != 2 {
		t.Fatal("approved duplicate was not created")
	}
}

func TestApprovalRejectsMissingFingerprint(t *testing.T) {
	store, candidate, _ := approvalFixture(t)

	_, err := store.CreateWithApproval(
		candidate, "",
	)

	if !errors.Is(err, ErrDuplicateIncident) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApprovalRejectsIncorrectFingerprint(t *testing.T) {
	store, candidate, _ := approvalFixture(t)

	_, err := store.CreateWithApproval(
		candidate, "incorrect",
	)

	if !errors.Is(err, ErrDuplicateIncident) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApprovalRejectsChangedMetadata(t *testing.T) {
	store, candidate, fingerprint :=
		approvalFixture(t)

	candidate.Metadata.Description = "Changed submission"

	_, err := store.CreateWithApproval(
		candidate, fingerprint,
	)

	if !errors.Is(err, ErrDuplicateIncident) {
		t.Fatalf("changed submission was accepted: %v", err)
	}
}

func TestApprovalRejectsNewConflict(t *testing.T) {
	store, candidate, fingerprint :=
		approvalFixture(t)

	another := testIncident(t)

	if _, err := store.CreateSeparate(another); err != nil {
		t.Fatal(err)
	}

	_, err := store.CreateWithApproval(
		candidate, fingerprint,
	)

	if !errors.Is(err, ErrDuplicateIncident) {
		t.Fatalf("new conflict was accepted: %v", err)
	}

	records, err := store.List()

	if err != nil || len(records) != 2 {
		t.Fatal("rejected approval modified storage")
	}
}

func TestApprovalRejectsReplay(t *testing.T) {
	store, candidate, fingerprint :=
		approvalFixture(t)

	if _, err := store.CreateWithApproval(
		candidate, fingerprint,
	); err != nil {
		t.Fatal(err)
	}

	retry := testIncident(t)

	_, err := store.CreateWithApproval(
		retry, fingerprint,
	)

	if !errors.Is(err, ErrDuplicateIncident) {
		t.Fatalf("replayed approval was accepted: %v", err)
	}
}

func TestApprovalFingerprintStableAcrossRetries(t *testing.T) {
	first := testIncident(t)
	candidate := testIncident(t)
	retry := testIncident(t)

	matches := FindDuplicates(
		candidate,
		[]Incident{first},
	)

	initial, err := DuplicateFingerprint(
		candidate, matches,
	)

	if err != nil {
		t.Fatal(err)
	}

	repeated, err := DuplicateFingerprint(
		retry, matches,
	)

	if err != nil {
		t.Fatal(err)
	}

	if initial != repeated {
		t.Fatal("generated identity affected fingerprint")
	}
}

func TestApprovalFingerprintOrderIndependent(t *testing.T) {
	candidate := testIncident(t)

	first := testIncident(t)
	second := testIncident(t)

	matches := FindDuplicates(
		candidate,
		[]Incident{first, second},
	)

	initial, err := DuplicateFingerprint(
		candidate, matches,
	)

	if err != nil {
		t.Fatal(err)
	}

	matches[0], matches[1] = matches[1], matches[0]

	repeated, err := DuplicateFingerprint(
		candidate, matches,
	)

	if err != nil {
		t.Fatal(err)
	}

	if initial != repeated {
		t.Fatal("discovery order affected fingerprint")
	}
}
