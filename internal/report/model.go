package report

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

const (
	MaxReportEvents    = 10000
	MaxReportTextBytes = 4 * 1024 * 1024
)

var (
	ErrInvalidReport  = errors.New("invalid report data")
	ErrReportTooLarge = errors.New("report exceeds export limits")
)

type Metadata struct {
	Title           string
	CaseNumber      string
	Investigator    string
	DisplayTimezone string
	GeneratedAt     time.Time
}

type Reference struct {
	Label string
	URL   string
}

type Event struct {
	Date        string
	Time        string
	Title       string
	Description string
	Source      string
	Color       string
	Tags        []string
	Attachments []string
	References  []Reference
}

type Report struct {
	Metadata Metadata
	Events   []Event
}

func NewReport(
	metadata Metadata,
	events []timeline.Event,
) (Report, error) {
	if strings.TrimSpace(metadata.Title) == "" ||
		strings.TrimSpace(metadata.Investigator) == "" ||
		metadata.GeneratedAt.IsZero() ||
		metadata.DisplayTimezone == "" ||
		metadata.DisplayTimezone == "Local" {
		return Report{}, ErrInvalidReport
	}

	location, err := time.LoadLocation(
		metadata.DisplayTimezone,
	)

	if err != nil {
		return Report{}, ErrInvalidReport
	}

	if len(events) > MaxReportEvents {
		return Report{}, ErrReportTooLarge
	}

	visible := make([]timeline.Event, 0, len(events))

	for _, event := range events {
		if !event.HiddenFromPresentation {
			visible = append(visible, event)
		}
	}

	// Sort a separate slice. Never modify the case timeline.
	timeline.SortEvents(visible)

	result := Report{
		Metadata: metadata,
		Events:   make([]Event, 0, len(visible)),
	}

	for _, event := range visible {
		if event.Timestamp.UTC.IsZero() ||
			!timeline.ValidPresentationColor(
				event.PresentationColor,
			) {
			return Report{}, ErrInvalidReport
		}

		local := event.Timestamp.UTC.In(location)

		layout := "15:04:05"

		switch event.Timestamp.Precision {
		case "minute":
			layout = "15:04"

		case "second":

		default:
			count, err := strconv.Atoi(
				strings.TrimPrefix(
					event.Timestamp.Precision,
					"fraction-",
				),
			)

			if err != nil || count < 1 || count > 9 ||
				!strings.HasPrefix(
					event.Timestamp.Precision,
					"fraction-",
				) {
				return Report{}, ErrInvalidReport
			}

			layout += "." + strings.Repeat("0", count)
		}

		entry := Event{
			Date:        local.Format("2006-01-02"),
			Time:        local.Format(layout + " MST -07:00"),
			Title:       event.Title,
			Description: event.Description,
			Source:      event.EvidenceSource,
			Color:       event.PresentationColor,
			Tags:        slices.Clone(event.Tags),
		}

		for _, attachment := range event.Attachments {
			entry.Attachments = append(
				entry.Attachments,
				attachment.OriginalName,
			)
		}

		for _, reference := range event.References {
			entry.References = append(
				entry.References,
				Reference{
					Label: reference.Label,
					URL:   reference.URL,
				},
			)
		}

		result.Events = append(result.Events, entry)
	}

	if err := result.checkLimits(); err != nil {
		return Report{}, err
	}

	return result, nil
}

func (r Report) checkLimits() error {
	if len(r.Events) > MaxReportEvents {
		return ErrReportTooLarge
	}

	size := len(r.Metadata.Title) +
		len(r.Metadata.CaseNumber) +
		len(r.Metadata.Investigator) +
		len(r.Metadata.DisplayTimezone)

	for _, event := range r.Events {
		size += len(event.Date) +
			len(event.Time) +
			len(event.Title) +
			len(event.Description) +
			len(event.Source) +
			len(event.Color)

		for _, tag := range event.Tags {
			size += len(tag)
		}

		for _, name := range event.Attachments {
			size += len(name)
		}

		for _, reference := range event.References {
			size += len(reference.Label) +
				len(reference.URL)
		}

		if size > MaxReportTextBytes {
			return ErrReportTooLarge
		}
	}

	if size > MaxReportTextBytes {
		return ErrReportTooLarge
	}

	return nil
}
