package timeline

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

func TestTagValidation(t *testing.T) {
	allowed := []string{
		"Phishing",
		"Account Takeover",
		"Credential Access",
		"Endpoint Containment",
		"Investigación",
		strings.Repeat("a", MaxTagLength),
	}

	for _, value := range allowed {
		if !ValidTag(value) {
			t.Errorf("valid tag rejected: %q", value)
		}
	}

	blocked := []string{
		"",
		" ",
		" Phishing",
		"Phishing ",
		"line\nbreak",
		"tab\tcharacter",
		"hidden\u202e",
		"zero\u200bwidth",
		"invalid\xff",
		strings.Repeat("a", MaxTagLength+1),
	}

	for _, value := range blocked {
		if ValidTag(value) {
			t.Errorf("invalid tag accepted: %q", value)
		}
	}
}

func TestTagCollectionValidation(t *testing.T) {
	if err := ValidateTags(nil); err != nil {
		t.Fatal(err)
	}

	if err := ValidateTags([]string{
		"Phishing", "Containment",
	}); err != nil {
		t.Fatal(err)
	}

	invalid := [][]string{
		{"Phishing", "Phishing"},
		{"Phishing", "phishing"},
		{"Investigación", "INVESTIGACIÓN"},
		{"Valid", ""},
		make([]string, MaxTagsPerEvent+1),
	}

	for _, values := range invalid {
		if !errors.Is(
			ValidateTags(values),
			ErrInvalidTag,
		) {
			t.Errorf("invalid tag collection accepted: %v", values)
		}
	}
}

func TestTagEventLifecycle(t *testing.T) {
	investigator, err := profile.NewInvestigator(
		"Synthetic", "Investigator",
	)

	if err != nil {
		t.Fatal(err)
	}

	document, err := NewDocument(
		"12345678-1234-4234-8234-123456789abc",
	)

	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(
		2026, 11, 30, 12, 0, 0, 0, time.UTC,
	)

	input := EventInput{
		Title: "Synthetic authentication",
		Timestamp: TimestampInput{
			Date:     "2026-11-30",
			Time:     "10:00",
			Timezone: "UTC",
		},
		Tags: []string{
			"Phishing",
			"Account Takeover",
		},
	}

	added, err := document.Add(
		document.Revision,
		input,
		investigator,
		now,
	)

	if err != nil {
		t.Fatal(err)
	}

	original := added.Events[0]

	if !slices.Equal(original.Tags, input.Tags) {
		t.Fatal("event tags not saved")
	}

	// Input must not share mutable storage with the event.
	input.Tags[0] = "Modified input"

	if added.Events[0].Tags[0] != "Phishing" {
		t.Fatal("input mutation changed stored tags")
	}

	// Ordinary edits must preserve tags.
	input.Tags = nil
	input.Title = "Updated authentication"

	edited, err := added.Edit(
		added.Revision,
		original.ID,
		original.Revision,
		input,
		investigator,
		now.Add(time.Second),
	)

	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(
		edited.Events[0].Tags,
		original.Tags,
	) {
		t.Fatal("ordinary edit removed tags")
	}

	// A tag-only edit must produce a new revision.
	input.Tags = []string{"Containment"}

	classified, err := edited.Edit(
		edited.Revision,
		original.ID,
		edited.Events[0].Revision,
		input,
		investigator,
		now.Add(2*time.Second),
	)

	if err != nil {
		t.Fatal(err)
	}

	if classified.Revision != edited.Revision+1 {
		t.Fatal("tag-only edit did not create revision")
	}

	audit := classified.Audit[len(classified.Audit)-1]

	if !slices.Equal(audit.Before.Tags, original.Tags) ||
		!slices.Equal(audit.After.Tags, input.Tags) {
		t.Fatal("tag changes missing from audit history")
	}

	// Identical tags must not generate unnecessary revisions.
	unchanged, err := classified.Edit(
		classified.Revision,
		original.ID,
		classified.Events[0].Revision,
		input,
		investigator,
		now.Add(3*time.Second),
	)

	if err != nil {
		t.Fatal(err)
	}

	if unchanged.Revision != classified.Revision {
		t.Fatal("unchanged tags generated revision")
	}

	// Explicitly empty tags remove all assignments.
	input.Tags = []string{}

	cleared, err := unchanged.Edit(
		unchanged.Revision,
		original.ID,
		unchanged.Events[0].Revision,
		input,
		investigator,
		now.Add(4*time.Second),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(cleared.Events[0].Tags) != 0 {
		t.Fatal("tag removal failed")
	}

	// Historical audit snapshots retain their original tags.
	if cleared.Audit[0].After.Tags[0] != "Phishing" {
		t.Fatal("tag removal changed historical audit")
	}

	encoded, err := Encode(cleared)

	if err != nil {
		t.Fatal(err)
	}

	decoded, err := Decode(bytes.NewReader(encoded))

	if err != nil {
		t.Fatal(err)
	}

	reencoded, err := Encode(decoded)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(encoded, reencoded) {
		t.Fatal("tag serialization changed canonical bytes")
	}

	// Detect inconsistent event and audit state.
	tampered := decoded.clone()
	tampered.Events[0].Tags = []string{"Unexpected"}

	if tampered.Validate() == nil {
		t.Fatal("inconsistent tag state accepted")
	}
}

func TestTagCloneIsolation(t *testing.T) {
	original := Event{
		Tags: []string{"Phishing"},
	}

	cloned := original.clone()

	if !original.Equal(cloned) {
		t.Fatal("cloned event differs")
	}

	cloned.Tags[0] = "Modified"

	if original.Tags[0] != "Phishing" {
		t.Fatal("clone modified original tags")
	}

	if original.Equal(cloned) {
		t.Fatal("tag difference not detected")
	}
}
