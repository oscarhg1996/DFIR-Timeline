package timeline

import (
	"errors"
	"testing"
)

func TestExplicitUSTimezones(t *testing.T) {
	cases := []struct {
		zone   string
		offset int
		utc    string
	}{
		{"EST", -18000, "2026-11-30T10:14:11.123456789Z"},
		{"EDT", -14400, "2026-11-30T09:14:11.123456789Z"},
		{"CST", -21600, "2026-11-30T11:14:11.123456789Z"},
		{"CDT", -18000, "2026-11-30T10:14:11.123456789Z"},
		{"MST", -25200, "2026-11-30T12:14:11.123456789Z"},
		{"MDT", -21600, "2026-11-30T11:14:11.123456789Z"},
		{"PST", -28800, "2026-11-30T13:14:11.123456789Z"},
		{"PDT", -25200, "2026-11-30T12:14:11.123456789Z"},
	}

	for _, tc := range cases {
		t.Run(tc.zone, func(t *testing.T) {
			result, err := NormalizeTimestamp(
				TimestampInput{
					Date:     "2026-11-30",
					Time:     "05:14:11.123456789",
					Timezone: tc.zone,
				},
			)

			if err != nil {
				t.Fatal(err)
			}

			if result.Timezone != tc.zone ||
				result.OffsetSeconds != tc.offset ||
				result.Precision != "fraction-9" ||
				result.UTC.Format(
					"2006-01-02T15:04:05.999999999Z",
				) != tc.utc {
				t.Fatalf("incorrect normalization: %+v", result)
			}
		})
	}
}

func TestAutomaticDSTByEventDate(t *testing.T) {
	cases := []struct {
		date   string
		offset int
	}{
		{"2026-01-15", -18000},
		{"2026-07-15", -14400},
	}

	for _, tc := range cases {
		t.Run(tc.date, func(t *testing.T) {
			result, err := NormalizeTimestamp(
				TimestampInput{
					Date:     tc.date,
					Time:     "10:00:00",
					Timezone: "America/New_York",
				},
			)

			if err != nil {
				t.Fatal(err)
			}

			if result.OffsetSeconds != tc.offset {
				t.Fatal("incorrect automatic DST selection")
			}
		})
	}
}

func TestExplicitTimezoneResolvesFallDST(t *testing.T) {
	input := TimestampInput{
		Date:     "2026-11-01",
		Time:     "01:30:00",
		Timezone: "America/New_York",
	}

	_, err := NormalizeTimestamp(input)

	if !errors.Is(err, ErrAmbiguousTimestamp) {
		t.Fatal("ambiguous timestamp was accepted")
	}

	input.Timezone = "EDT"

	daylight, err := NormalizeTimestamp(input)

	if err != nil {
		t.Fatal(err)
	}

	input.Timezone = "EST"

	standard, err := NormalizeTimestamp(input)

	if err != nil {
		t.Fatal(err)
	}

	if daylight.UTC.Format(
		"2006-01-02T15:04:05Z",
	) != "2026-11-01T05:30:00Z" ||
		standard.UTC.Format(
			"2006-01-02T15:04:05Z",
		) != "2026-11-01T06:30:00Z" {
		t.Fatal("incorrect explicit DST resolution")
	}
}

func TestAutomaticTimezoneRejectsSpringGap(t *testing.T) {
	_, err := NormalizeTimestamp(
		TimestampInput{
			Date:     "2026-03-08",
			Time:     "02:30:00",
			Timezone: "America/New_York",
		},
	)

	if !errors.Is(err, ErrNonexistentTimestamp) {
		t.Fatal("nonexistent local timestamp was accepted")
	}
}

func TestExplicitTimezoneRejectsConflictingOffset(t *testing.T) {
	_, err := NormalizeTimestamp(
		TimestampInput{
			Date:      "2026-11-30",
			Time:      "10:00",
			Timezone:  "EST",
			UTCOffset: "-04:00",
		},
	)

	if !errors.Is(err, ErrInvalidOffset) {
		t.Fatal("conflicting offset was accepted")
	}
}
