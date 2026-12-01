package incident

import (
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

func TestTimelinePresentationColorLifecycle(t *testing.T) {
	f := newTimelineFixture(t)

	input := syntheticEvent(
		"Synthetic color test", "10:00", "UTC",
	)

	added := f.add(t, f.load(t), input)
	original := added.Document.Events[0]

	if original.PresentationColor != "" {
		t.Fatal("legacy-compatible default color expected")
	}

	red := "red"
	input.PresentationColor = &red

	colored, err := f.store.EditEventByID(
		f.record.ID,
		added.Document.Revision,
		added.VersionToken,
		original.ID,
		original.Revision,
		input,
		f.investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	event := colored.Document.Events[0]

	if event.PresentationColor != "red" ||
		event.Timestamp != original.Timestamp ||
		event.ID != original.ID ||
		event.Title != original.Title ||
		event.Revision != 2 {
		t.Fatal("incorrect color update")
	}

	audit := colored.Document.Audit[1]

	if audit.Before == nil ||
		audit.After == nil ||
		audit.Before.PresentationColor != "" ||
		audit.After.PresentationColor != "red" {
		t.Fatal("color change not audited")
	}

	// Older clients and ordinary edits omit the color.
	input.PresentationColor = nil
	input.Description = "Updated description"

	edited, err := f.store.EditEventByID(
		f.record.ID,
		colored.Document.Revision,
		colored.VersionToken,
		event.ID,
		event.Revision,
		input,
		f.investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	if edited.Document.Events[0].PresentationColor != "red" {
		t.Fatal("ordinary edit removed assigned color")
	}

	gray := "gray"
	input.PresentationColor = &gray

	cleared, err := f.store.EditEventByID(
		f.record.ID,
		edited.Document.Revision,
		edited.VersionToken,
		event.ID,
		edited.Document.Events[0].Revision,
		input,
		f.investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	if cleared.Document.Events[0].PresentationColor != "" {
		t.Fatal("default color was not restored")
	}

	saved := f.load(t)

	if saved.VersionToken != cleared.VersionToken {
		t.Fatal("persisted color state differs")
	}
}

func TestTimelineRejectsInvalidPresentationColor(t *testing.T) {
	f := newTimelineFixture(t)
	initial := f.load(t)

	input := syntheticEvent(
		"Invalid color test", "10:00", "UTC",
	)

	invalid := "invalid-color"
	input.PresentationColor = &invalid

	_, err := f.store.AddEventByID(
		f.record.ID,
		initial.Document.Revision,
		initial.VersionToken,
		input,
		f.investigator,
	)

	if err == nil {
		t.Fatal("invalid presentation color accepted")
	}

	saved := f.load(t)

	if saved.VersionToken != initial.VersionToken {
		t.Fatal("invalid color modified timeline")
	}
}

func TestPresentationColorAllowlist(t *testing.T) {
	for _, color := range []string{
		"", "gray", "blue", "green",
		"yellow", "orange", "red", "purple", "pink",
	} {
		if !timeline.ValidPresentationColor(color) {
			t.Fatalf("approved color rejected: %q", color)
		}
	}

	for _, color := range []string{
		"#ff0000",
		"RED",
		"transparent",
		"url(example.invalid)",
		"<script>",
	} {
		if timeline.ValidPresentationColor(color) {
			t.Fatalf("invalid color accepted: %q", color)
		}
	}
}
