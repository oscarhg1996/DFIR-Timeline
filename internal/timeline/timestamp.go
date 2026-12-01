package timeline

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "time/tzdata"
)

var (
	ErrInvalidSourceTimestamp = errors.New(
		"invalid source timestamp",
	)
	ErrInvalidSourceTimezone = errors.New(
		"invalid source timezone",
	)
	ErrAmbiguousTimestamp = errors.New(
		"ambiguous local timestamp",
	)
	ErrNonexistentTimestamp = errors.New(
		"nonexistent local timestamp",
	)
	ErrInvalidOffset = errors.New(
		"invalid source UTC offset",
	)
)

var datePattern = regexp.MustCompile(
	`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`,
)

var timePattern = regexp.MustCompile(
	`^[0-9]{2}:[0-9]{2}(:[0-9]{2}(\.[0-9]{1,9})?)?$`,
)

var offsetPattern = regexp.MustCompile(
	`^[+-][0-9]{2}:[0-9]{2}$`,
)

type TimestampInput struct {
	Date      string `json:"date"`
	Time      string `json:"time"`
	Timezone  string `json:"timezone"`
	UTCOffset string `json:"utc_offset,omitempty"`
}

type SourceTimestamp struct {
	Date          string    `json:"date"`
	Time          string    `json:"time"`
	Timezone      string    `json:"timezone"`
	OffsetSeconds int       `json:"offset_seconds"`
	Precision     string    `json:"precision"`
	UTC           time.Time `json:"utc"`
}

func parseOffset(value string) (int, error) {
	if !offsetPattern.MatchString(value) {
		return 0, ErrInvalidOffset
	}

	hours, _ := strconv.Atoi(value[1:3])
	minutes, _ := strconv.Atoi(value[4:6])

	if hours > 14 || minutes > 59 ||
		(hours == 14 && minutes != 0) {
		return 0, ErrInvalidOffset
	}

	seconds := hours*3600 + minutes*60

	if value[0] == '-' {
		seconds = -seconds
	}

	return seconds, nil
}

func parseWallTime(input TimestampInput) (
	time.Time, string, error,
) {
	if !datePattern.MatchString(input.Date) ||
		!timePattern.MatchString(input.Time) {
		return time.Time{}, "", ErrInvalidSourceTimestamp
	}

	layout := "2006-01-02T15:04:05"
	precision := "second"

	if len(input.Time) == 5 {
		layout = "2006-01-02T15:04"
		precision = "minute"
	}

	if position := strings.IndexByte(
		input.Time, '.',
	); position >= 0 {
		precision = "fraction-" + strconv.Itoa(
			len(input.Time)-position-1,
		)
	}

	wall, err := time.Parse(
		layout, input.Date+"T"+input.Time,
	)

	if err != nil || wall.Year() < 1 {
		return time.Time{}, "", ErrInvalidSourceTimestamp
	}

	return wall, precision, nil
}

func explicitUSOffset(zone string) (int, bool) {
	switch zone {
	case "EST":
		return -5 * 3600, true
	case "EDT":
		return -4 * 3600, true
	case "CST":
		return -6 * 3600, true
	case "CDT":
		return -5 * 3600, true
	case "MST":
		return -7 * 3600, true
	case "MDT":
		return -6 * 3600, true
	case "PST":
		return -8 * 3600, true
	case "PDT":
		return -7 * 3600, true
	default:
		return 0, false
	}
}

func NormalizeTimestamp(
	input TimestampInput,
) (SourceTimestamp, error) {
	wall, precision, err := parseWallTime(input)

	if err != nil {
		return SourceTimestamp{}, err
	}

	zone := input.Timezone

	if zone == "" || zone == "Local" ||
		len(zone) > 128 ||
		strings.Contains(zone, "\\") {
		return SourceTimestamp{}, ErrInvalidSourceTimezone
	}

	var location *time.Location

	if offset, explicit := explicitUSOffset(zone); explicit {
		location = time.FixedZone(zone, offset)
	} else if offsetPattern.MatchString(zone) {
		offset, err := parseOffset(zone)

		if err != nil {
			return SourceTimestamp{}, err
		}

		location = time.FixedZone(zone, offset)
	} else {
		location, err = time.LoadLocation(zone)

		if err != nil {
			return SourceTimestamp{}, ErrInvalidSourceTimezone
		}
	}

	// Collect applicable offsets surrounding the
	// submitted local timestamp, including DST transitions.
	offsets := make(map[int]bool)

	end := wall.Add(48 * time.Hour)

	for instant := wall.Add(-48 * time.Hour); !instant.After(end); {

		local := instant.In(location)
		_, offset := local.Zone()

		offsets[offset] = true

		_, next := local.ZoneBounds()

		if next.IsZero() || !next.After(instant) ||
			next.After(end) {
			break
		}

		instant = next
	}

	var candidates []time.Time

	for offset := range offsets {
		candidate := wall.Add(
			-time.Duration(offset) * time.Second,
		).UTC()

		local := candidate.In(location)

		if local.Year() == wall.Year() &&
			local.Month() == wall.Month() &&
			local.Day() == wall.Day() &&
			local.Hour() == wall.Hour() &&
			local.Minute() == wall.Minute() &&
			local.Second() == wall.Second() &&
			local.Nanosecond() == wall.Nanosecond() {

			candidates = append(candidates, candidate)
		}
	}

	if len(candidates) == 0 {
		return SourceTimestamp{}, ErrNonexistentTimestamp
	}

	if input.UTCOffset != "" {
		expected, err := parseOffset(input.UTCOffset)

		if err != nil {
			return SourceTimestamp{}, err
		}

		matched := make([]time.Time, 0, 1)

		for _, candidate := range candidates {
			_, offset := candidate.In(location).Zone()

			if offset == expected {
				matched = append(matched, candidate)
			}
		}

		candidates = matched

		if len(candidates) == 0 {
			return SourceTimestamp{}, ErrInvalidOffset
		}
	}

	if len(candidates) != 1 {
		return SourceTimestamp{}, ErrAmbiguousTimestamp
	}

	normalized := candidates[0]

	if normalized.Year() < 1 ||
		normalized.Year() > 9999 {
		return SourceTimestamp{}, ErrInvalidSourceTimestamp
	}

	_, offset := normalized.In(location).Zone()

	return SourceTimestamp{
		Date:          input.Date,
		Time:          input.Time,
		Timezone:      input.Timezone,
		OffsetSeconds: offset,
		Precision:     precision,
		UTC:           normalized,
	}, nil
}
