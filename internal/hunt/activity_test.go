package hunt

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func testActivityInput() ActivityInput {
	return ActivityInput{
		Title:         "Reported domain connections",
		Category:      "Network",
		Platform:      "Microsoft Defender XDR",
		QueryLanguage: "KQL",
		Description:   "Search endpoint network telemetry.",
		Query:         "DeviceNetworkEvents",
	}
}

func TestNewActivityDefaults(t *testing.T) {
	activity, err := NewActivity(testActivityInput())

	if err != nil {
		t.Fatal(err)
	}

	if activity.Status != ActivityPending ||
		activity.Disposition != DispositionNotAssessed ||
		activity.ResultCount != nil ||
		activity.CreatedAt.Location() != time.UTC {
		t.Fatal("unexpected activity defaults")
	}
}

func TestNewActivityNormalizesTimezone(t *testing.T) {
	input := testActivityInput()

	eastern := time.FixedZone("EST", -5*60*60)

	start := time.Date(
		2026, 12, 1, 8, 0, 0, 0, eastern,
	)

	input.SearchStart = &start

	activity, err := NewActivity(input)

	if err != nil {
		t.Fatal(err)
	}

	if activity.SearchStart.Location() != time.UTC ||
		activity.SearchStart.Hour() != 13 ||
		!activity.SearchStart.Equal(start) {
		t.Fatal("timestamp was not normalized correctly")
	}
}

func TestNewActivityZeroResults(t *testing.T) {
	input := testActivityInput()

	var count uint64 = 0

	input.ResultCount = &count
	input.Status = ActivityCompleted
	input.Disposition = DispositionNoMatches

	activity, err := NewActivity(input)

	if err != nil {
		t.Fatal(err)
	}

	if activity.ResultCount == nil ||
		*activity.ResultCount != 0 {
		t.Fatal("zero results were not preserved")
	}
}

func TestNewActivityManualReview(t *testing.T) {
	activity, err := NewActivity(ActivityInput{
		Title:       "Manual firewall review",
		Category:    "Perimeter",
		Findings:    "Reviewed firewall configuration.",
		Status:      ActivityCompleted,
		Disposition: DispositionBenign,
	})

	if err != nil {
		t.Fatal(err)
	}

	if activity.Query != "" {
		t.Fatal("unexpected query")
	}
}

func TestStoreAddActivity(t *testing.T) {
	store := testStore(t)
	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	updated, err := store.AddActivity(
		record.ID,
		record.Revision,
		testActivityInput(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if updated.Revision != 2 ||
		len(updated.Activities) != 1 {
		t.Fatal("activity was not added")
	}

	saved, err := store.Get(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	if len(saved.Activities) != 1 ||
		saved.Activities[0].Title !=
			"Reported domain connections" {
		t.Fatal("activity was not persisted")
	}
}

func TestStoreUpdateActivity(t *testing.T) {
	store := testStore(t)
	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	input := testActivityInput()

	added, err := store.AddActivity(
		record.ID,
		record.Revision,
		input,
	)

	if err != nil {
		t.Fatal(err)
	}

	original := added.Activities[0]

	var count uint64 = 0

	input.Status = ActivityCompleted
	input.Disposition = DispositionNoMatches
	input.ResultCount = &count
	input.Findings = "No matching network events."

	updated, err := store.UpdateActivity(
		record.ID,
		added.Revision,
		original.ID,
		input,
	)

	if err != nil {
		t.Fatal(err)
	}

	activity := updated.Activities[0]

	if updated.Revision != 3 ||
		activity.ID != original.ID ||
		!activity.CreatedAt.Equal(original.CreatedAt) ||
		activity.Status != ActivityCompleted ||
		activity.Disposition != DispositionNoMatches ||
		activity.Findings != input.Findings {
		t.Fatal("activity update failed")
	}
}

func TestActivityPreservesIntelligence(t *testing.T) {
	store := testStore(t)
	record := testHunt(t)

	record.Intelligence = testImport(t).Intelligence
	record.Assessment.Conclusion = "Existing assessment"

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	updated, err := store.AddActivity(
		record.ID,
		record.Revision,
		testActivityInput(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(
		updated.Intelligence,
		record.Intelligence,
	) || updated.Assessment != record.Assessment {
		t.Fatal("activity changed unrelated hunt data")
	}
}

func TestActivityStaleRevisionRejected(t *testing.T) {
	store := testStore(t)
	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	updated, err := store.AddActivity(
		record.ID,
		record.Revision,
		testActivityInput(),
	)

	if err != nil {
		t.Fatal(err)
	}

	_, err = store.AddActivity(
		record.ID,
		record.Revision,
		testActivityInput(),
	)

	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatal("stale activity creation accepted")
	}

	_, err = store.UpdateActivity(
		record.ID,
		record.Revision,
		updated.Activities[0].ID,
		testActivityInput(),
	)

	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatal("stale activity update accepted")
	}
}

func TestActivityMissingIdentifier(t *testing.T) {
	store := testStore(t)
	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	id, err := generateID()

	if err != nil {
		t.Fatal(err)
	}

	_, err = store.UpdateActivity(
		record.ID,
		record.Revision,
		id,
		testActivityInput(),
	)

	if !errors.Is(err, ErrActivityNotFound) {
		t.Fatal("missing activity was not rejected")
	}
}

func TestInvalidActivityPreservesHunt(t *testing.T) {
	store := testStore(t)
	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	input := testActivityInput()
	input.Title = ""

	if _, err := store.AddActivity(
		record.ID,
		record.Revision,
		input,
	); err == nil {
		t.Fatal("invalid activity accepted")
	}

	saved, err := store.Get(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	if saved.Revision != 1 ||
		len(saved.Activities) != 0 {
		t.Fatal("invalid activity modified the hunt")
	}
}
