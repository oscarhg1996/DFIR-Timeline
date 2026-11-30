package incident

import (
	"errors"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

func TestEvidenceTransactionCreateAndReload(t *testing.T) {
	f := newTimelineFixture(t)
	initial := f.load(t)

	input := syntheticEvent(
		"Evidence transaction", "10:00", "UTC",
	)

	saved, err := f.store.AddEventWithEvidenceByID(
		f.record.ID,
		initial.Document.Revision,
		initial.VersionToken,
		input,
		[]EvidenceUpload{
			{
				OriginalName: "Email.eml",
				Reader:       strings.NewReader("Synthetic email"),
			},
			{
				OriginalName: "Trace.csv",
				Reader:       strings.NewReader("Synthetic trace"),
			},
		},
		f.investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	event := saved.Document.Events[0]

	if len(event.Attachments) != 2 {
		t.Fatal("attachment associations missing")
	}

	audit := saved.Document.Audit[0]

	if audit.After == nil ||
		!audit.After.Equal(event) {
		t.Fatal("attachment creation not audited")
	}

	reloaded := f.load(t)

	if reloaded.VersionToken != saved.VersionToken ||
		!reloaded.Document.Events[0].Equal(event) {
		t.Fatal("attachment state did not persist")
	}

	root, err := f.store.openTimelineRootLocked(f.record.ID)

	if err != nil {
		t.Fatal(err)
	}

	defer root.Close()

	for _, attachment := range event.Attachments {
		if err := verifyEvidence(root, attachment); err != nil {
			t.Fatal(err)
		}
	}
}

type countingEvidenceReader struct {
	calls int
}

func (r *countingEvidenceReader) Read(p []byte) (int, error) {
	r.calls++
	return 0, errors.New("reader should not be consumed")
}

func TestEvidenceTransactionRejectsStaleVersionBeforeCopy(t *testing.T) {
	f := newTimelineFixture(t)
	initial := f.load(t)

	input := syntheticEvent(
		"Conflict test", "10:00", "UTC",
	)

	reader := &countingEvidenceReader{}

	_, err := f.store.AddEventWithEvidenceByID(
		f.record.ID,
		initial.Document.Revision,
		strings.Repeat("0", 64),
		input,
		[]EvidenceUpload{
			{
				OriginalName: "Evidence.txt",
				Reader:       reader,
			},
		},
		f.investigator,
	)

	if !errors.Is(err, timeline.ErrTimelineConflict) {
		t.Fatal("expected timeline conflict")
	}

	if reader.calls != 0 {
		t.Fatal("evidence read before version validation")
	}

	if f.load(t).VersionToken != initial.VersionToken {
		t.Fatal("conflicting upload modified timeline")
	}
}

func TestEvidenceTransactionRejectsInvalidEventBeforeCopy(t *testing.T) {
	f := newTimelineFixture(t)
	initial := f.load(t)

	input := syntheticEvent("", "10:00", "UTC")
	input.Title = ""

	reader := &countingEvidenceReader{}

	_, err := f.store.AddEventWithEvidenceByID(
		f.record.ID,
		initial.Document.Revision,
		initial.VersionToken,
		input,
		[]EvidenceUpload{
			{
				OriginalName: "Evidence.txt",
				Reader:       reader,
			},
		},
		f.investigator,
	)

	if err == nil {
		t.Fatal("invalid event accepted")
	}

	if reader.calls != 0 {
		t.Fatal("evidence read before event validation")
	}

	if f.load(t).VersionToken != initial.VersionToken {
		t.Fatal("invalid event modified timeline")
	}
}

func TestEvidenceTransactionFailedUploadPreservesTimeline(t *testing.T) {
	f := newTimelineFixture(t)
	initial := f.load(t)

	input := syntheticEvent(
		"Failed attachment", "10:00", "UTC",
	)

	_, err := f.store.AddEventWithEvidenceByID(
		f.record.ID,
		initial.Document.Revision,
		initial.VersionToken,
		input,
		[]EvidenceUpload{
			{
				OriginalName: "First.txt",
				Reader:       strings.NewReader("Completed copy"),
			},
			{
				OriginalName: "Failed.txt",
				Reader:       failingEvidenceReader{},
			},
		},
		f.investigator,
	)

	if !errors.Is(err, ErrEvidenceWriteFailed) {
		t.Fatal("expected evidence write failure")
	}

	reloaded := f.load(t)

	if reloaded.VersionToken != initial.VersionToken ||
		len(reloaded.Document.Events) != 0 {
		t.Fatal("failed attachment committed an event")
	}
}

func TestEvidenceTransactionRemovalRetainsHistoricalFile(t *testing.T) {
	f := newTimelineFixture(t)
	initial := f.load(t)

	input := syntheticEvent(
		"Historical evidence", "10:00", "UTC",
	)

	added, err := f.store.AddEventWithEvidenceByID(
		f.record.ID,
		initial.Document.Revision,
		initial.VersionToken,
		input,
		[]EvidenceUpload{
			{
				OriginalName: "Historical.txt",
				Reader:       strings.NewReader("Synthetic evidence"),
			},
		},
		f.investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	event := added.Document.Events[0]
	attachment := event.Attachments[0]

	edited, err := f.store.EditEventWithEvidenceByID(
		f.record.ID,
		added.Document.Revision,
		added.VersionToken,
		event.ID,
		event.Revision,
		input,
		[]string{},
		nil,
		f.investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(edited.Document.Events[0].Attachments) != 0 {
		t.Fatal("attachment association was not removed")
	}

	audit := edited.Document.Audit[1]

	if audit.Before == nil ||
		len(audit.Before.Attachments) != 1 ||
		audit.After == nil ||
		len(audit.After.Attachments) != 0 {
		t.Fatal("attachment removal was not audited")
	}

	root, err := f.store.openTimelineRootLocked(f.record.ID)

	if err != nil {
		t.Fatal(err)
	}

	defer root.Close()

	if err := verifyEvidence(root, attachment); err != nil {
		t.Fatal("historical evidence was lost", err)
	}
}

func TestEvidenceTransactionOrdinaryEditPreservesAttachments(t *testing.T) {
	f := newTimelineFixture(t)
	initial := f.load(t)

	input := syntheticEvent(
		"Original event", "10:00", "UTC",
	)

	added, err := f.store.AddEventWithEvidenceByID(
		f.record.ID,
		initial.Document.Revision,
		initial.VersionToken,
		input,
		[]EvidenceUpload{
			{
				OriginalName: "Source.txt",
				Reader:       strings.NewReader("Synthetic evidence"),
			},
		},
		f.investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	event := added.Document.Events[0]

	input.Title = "Updated event"

	edited, err := f.store.EditEventByID(
		f.record.ID,
		added.Document.Revision,
		added.VersionToken,
		event.ID,
		event.Revision,
		input,
		f.investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	attachments := edited.Document.Events[0].Attachments

	if len(attachments) != 1 ||
		attachments[0] != event.Attachments[0] {
		t.Fatal("ordinary event edit removed evidence")
	}
}

func TestEvidenceTransactionRejectsUnknownAttachmentID(t *testing.T) {
	event := timeline.Event{}

	_, err := selectRetainedEvidence(
		event,
		[]string{"00000000-0000-4000-8000-000000000001"},
	)

	if !errors.Is(err, timeline.ErrInvalidAttachment) {
		t.Fatal("unknown attachment reference accepted")
	}
}

func TestEvidenceTransactionRejectsDuplicateRetainedID(t *testing.T) {
	attachment := timeline.Attachment{
		ID: "00000000-0000-4000-8000-000000000001",
	}

	event := timeline.Event{
		Attachments: []timeline.Attachment{attachment},
	}

	_, err := selectRetainedEvidence(
		event,
		[]string{attachment.ID, attachment.ID},
	)

	if !errors.Is(err, timeline.ErrInvalidAttachment) {
		t.Fatal("duplicate attachment reference accepted")
	}
}

func TestEvidenceTransactionBatchBudget(t *testing.T) {
	remaining := int64(3)

	reader := evidenceBudgetReader{
		source:    strings.NewReader("1234"),
		remaining: &remaining,
	}

	buffer := make([]byte, 10)

	_, err := reader.Read(buffer)

	if !errors.Is(err, ErrEvidenceBatchTooLarge) {
		t.Fatal("aggregate evidence limit not enforced")
	}
}
