package timeline

import (
	"errors"
	"testing"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

func TestNormalizeTimestamp(t *testing.T) {
	cases := []struct {
		name     string
		input    TimestampInput
		expected string
	}{
		{
			"UTC",
			TimestampInput{
				Date:     "2026-11-30",
				Time:     "10:00:00",
				Timezone: "UTC",
			},
			"2026-11-30T10:00:00Z",
		},
		{
			"Eastern winter",
			TimestampInput{
				Date:     "2026-11-30",
				Time:     "05:00:00",
				Timezone: "America/New_York",
			},
			"2026-11-30T10:00:00Z",
		},
		{
			"Eastern summer",
			TimestampInput{
				Date:     "2026-07-01",
				Time:     "06:00:00",
				Timezone: "America/New_York",
			},
			"2026-07-01T10:00:00Z",
		},
		{
			"Fixed offset",
			TimestampInput{
				Date:     "2026-11-30",
				Time:     "15:30:00",
				Timezone: "+05:30",
			},
			"2026-11-30T10:00:00Z",
		},
		{
			"Nanoseconds",
			TimestampInput{
				Date:     "2026-11-30",
				Time:     "10:00:00.123456789",
				Timezone: "UTC",
			},
			"2026-11-30T10:00:00.123456789Z",
		},
		{
			"Previous UTC date",
			TimestampInput{
				Date:     "2026-11-30",
				Time:     "01:00",
				Timezone: "+05:30",
			},
			"2026-11-29T19:30:00Z",
		},
		{
			"Next UTC date",
			TimestampInput{
				Date:     "2026-11-30",
				Time:     "23:00",
				Timezone: "America/New_York",
			},
			"2026-12-01T04:00:00Z",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := NormalizeTimestamp(tc.input)

			if err != nil {
				t.Fatal(err)
			}

			if result.UTC.Format(time.RFC3339Nano) != tc.expected {
				t.Fatalf("unexpected UTC: %v", result.UTC)
			}

			if result.Date != tc.input.Date ||
				result.Time != tc.input.Time ||
				result.Timezone != tc.input.Timezone {
				t.Fatal("original timestamp modified")
			}
		})
	}
}

func TestAmbiguousTimestamp(t *testing.T) {
	input := TimestampInput{
		Date:     "2026-11-01",
		Time:     "01:30:00",
		Timezone: "America/New_York",
	}

	_, err := NormalizeTimestamp(input)

	if !errors.Is(err, ErrAmbiguousTimestamp) {
		t.Fatalf("expected ambiguous timestamp: %v", err)
	}

	input.UTCOffset = "-04:00"

	first, err := NormalizeTimestamp(input)

	if err != nil {
		t.Fatal(err)
	}

	input.UTCOffset = "-05:00"

	second, err := NormalizeTimestamp(input)

	if err != nil {
		t.Fatal(err)
	}

	if second.UTC.Sub(first.UTC) != time.Hour {
		t.Fatal("DST ambiguity incorrectly resolved")
	}

	input.UTCOffset = "-06:00"

	if _, err := NormalizeTimestamp(input); !errors.Is(err, ErrInvalidOffset) {
		t.Fatal("invalid offset accepted")
	}
}

func TestNonexistentTimestamp(t *testing.T) {
	_, err := NormalizeTimestamp(TimestampInput{
		Date:     "2026-03-08",
		Time:     "02:30:00",
		Timezone: "America/New_York",
	})

	if !errors.Is(err, ErrNonexistentTimestamp) {
		t.Fatalf("expected nonexistent timestamp: %v", err)
	}
}

func TestInvalidTimestamps(t *testing.T) {
	inputs := []TimestampInput{
		{Date: "", Time: "10:00", Timezone: "UTC"},
		{Date: "2026-11-30", Time: "", Timezone: "UTC"},
		{Date: "2026-11-30", Time: "10:00"},
		{Date: "2026-02-30", Time: "10:00", Timezone: "UTC"},
		{Date: "2026-11-30", Time: "25:00", Timezone: "UTC"},
		{Date: "2026-11-30", Time: "10:00", Timezone: "Local"},
		{Date: "2026-11-30", Time: "10:00", Timezone: "+15:00"},
		{Date: "2026-11-30", Time: "10:00", Timezone: "Invalid/Zone"},
		{Date: "2026-11-30", Time: "10:00:60", Timezone: "UTC"},
		{Date: "2026-11-30", Time: "10:00:00.1234567890", Timezone: "UTC"},
	}

	for _, input := range inputs {
		if _, err := NormalizeTimestamp(input); err == nil {
			t.Fatalf("invalid timestamp accepted: %+v", input)
		}
	}
}

func TestTimestampPrecision(t *testing.T) {
	cases := map[string]string{
		"10:00":              "minute",
		"10:00:00":           "second",
		"10:00:00.120":       "fraction-3",
		"10:00:00.123456789": "fraction-9",
	}

	for value, expected := range cases {
		result, err := NormalizeTimestamp(TimestampInput{
			Date:     "2026-11-30",
			Time:     value,
			Timezone: "UTC",
		})

		if err != nil {
			t.Fatal(err)
		}

		if result.Precision != expected {
			t.Fatal("timestamp precision not preserved")
		}
	}
}

func TestNewEvent(t *testing.T) {
	investigator, err := profile.NewInvestigator(
		"Synthetic", "Investigator",
	)

	if err != nil {
		t.Fatal(err)
	}

	input := EventInput{
		Timestamp: TimestampInput{
			Date:     "2026-11-30",
			Time:     "10:00:00",
			Timezone: "UTC",
		},
		Title:          "Synthetic email received",
		EvidenceSource: "Email logs",
	}

	event, err := NewEvent(
		input, investigator, time.Now(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(event.ID) != 36 ||
		event.Revision != 1 ||
		event.Title != input.Title ||
		event.HiddenFromPresentation ||
		event.CreatedBy != investigator ||
		event.UpdatedBy != investigator {
		t.Fatal("invalid generated event")
	}

	input.Title = ""

	if _, err := NewEvent(
		input, investigator, time.Now(),
	); err == nil {
		t.Fatal("empty event title accepted")
	}
}

func TestSortEvents(t *testing.T) {
	earlier := time.Date(
		2026, 11, 30, 10, 0, 0, 0, time.UTC,
	)

	later := earlier.Add(time.Minute)

	events := []Event{
		{ID: "c", Timestamp: SourceTimestamp{UTC: later}},
		{ID: "b", Timestamp: SourceTimestamp{UTC: earlier}},
		{ID: "a", Timestamp: SourceTimestamp{UTC: earlier}},
	}

	SortEvents(events)

	if events[0].ID != "a" ||
		events[1].ID != "b" ||
		events[2].ID != "c" {
		t.Fatal("incorrect chronological ordering")
	}
}
