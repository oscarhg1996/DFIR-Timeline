package hunt

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxTitleLength       = 250
	MaxCaseNumberLength  = 100
	MaxDescriptionLength = 20000
	MaxQueryLength       = 100000
	MaxIndicatorLength   = 8192
	MaxCollectionSize    = 10000
)

var idPattern = regexp.MustCompile(
	`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
)

func validText(
	value string,
	maximum int,
	required bool,
	multiline bool,
) bool {
	if !utf8.ValidString(value) ||
		utf8.RuneCountInString(value) > maximum {
		return false
	}

	if required && strings.TrimSpace(value) == "" {
		return false
	}

	for _, char := range value {
		if multiline &&
			(char == '\n' || char == '\r' || char == '\t') {
			continue
		}

		if unicode.IsControl(char) {
			return false
		}
	}

	return true
}

func validTimestamp(value time.Time) bool {
	return !value.IsZero() &&
		value.Location() == time.UTC &&
		value.Year() >= 1 &&
		value.Year() <= 9999
}

func validStatus(value Status) bool {
	switch value {
	case StatusOpen, StatusInProgress,
		StatusOnHold, StatusClosed:
		return true
	}

	return false
}

func validActivityStatus(value ActivityStatus) bool {
	switch value {
	case ActivityPending, ActivityInProgress,
		ActivityCompleted:
		return true
	}

	return false
}

func validDisposition(value Disposition) bool {
	switch value {
	case DispositionNotAssessed,
		DispositionNoMatches,
		DispositionBenign,
		DispositionSuspicious,
		DispositionMalicious,
		DispositionInconclusive,
		DispositionVisibilityGap,
		DispositionNotApplicable:
		return true
	}

	return false
}

func validSourceURL(value string) bool {
	if !validText(value, 8192, true, false) {
		return false
	}

	parsed, err := url.Parse(value)

	return err == nil &&
		parsed.Hostname() != "" &&
		parsed.User == nil &&
		(parsed.Scheme == "https" ||
			parsed.Scheme == "http")
}

func (h Hunt) Validate() error {
	if h.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported hunt schema")
	}

	if !idPattern.MatchString(h.ID) {
		return fmt.Errorf("invalid hunt identifier")
	}

	if h.Revision == 0 {
		return fmt.Errorf("invalid hunt revision")
	}

	if !validText(h.Metadata.Title,
		MaxTitleLength, true, false) ||
		strings.TrimSpace(h.Metadata.Title) != h.Metadata.Title {
		return fmt.Errorf("invalid hunt title")
	}

	if !validText(h.Metadata.CaseNumber,
		MaxCaseNumberLength, false, false) ||
		!validText(h.Metadata.Investigator,
			MaxTitleLength, false, false) {
		return fmt.Errorf("invalid hunt metadata")
	}

	for _, value := range []string{
		h.Metadata.Objective,
		h.Metadata.Scope,
		h.Assessment.ExecutiveSummary,
		h.Assessment.Conclusion,
		h.Assessment.Limitations,
		h.Assessment.Recommendations,
	} {
		if !validText(value,
			MaxDescriptionLength, false, true) {
			return fmt.Errorf("invalid hunt text")
		}
	}

	if !validStatus(h.Metadata.Status) {
		return fmt.Errorf("invalid hunt status")
	}

	if !validTimestamp(h.CreatedAt) ||
		!validTimestamp(h.UpdatedAt) ||
		h.UpdatedAt.Before(h.CreatedAt) {
		return fmt.Errorf("invalid hunt timestamps")
	}

	if err := h.Intelligence.Validate(); err != nil {
		return err
	}

	if len(h.Activities) > MaxCollectionSize {
		return fmt.Errorf("too many hunting activities")
	}

	seen := make(map[string]bool)

	evidenceSeen := make(map[string]bool)

	for _, activity := range h.Activities {
		if len(activity.Evidence) > MaxEvidencePerActivity {
			return ErrInvalidEvidence
		}

		for _, attachment := range activity.Evidence {
			if err := attachment.Validate(); err != nil {
				return err
			}

			if evidenceSeen[attachment.ID] {
				return ErrInvalidEvidence
			}

			evidenceSeen[attachment.ID] = true
		}
		if err := activity.Validate(); err != nil {
			return err
		}

		if seen[activity.ID] {
			return fmt.Errorf("duplicate activity identifier")
		}

		seen[activity.ID] = true
	}

	return nil
}

func (i Intelligence) Validate() error {
	if !validText(i.Summary,
		MaxDescriptionLength, false, true) {
		return fmt.Errorf("invalid intelligence summary")
	}

	for _, values := range [][]string{
		i.ThreatActors,
		i.Malware,
		i.Vulnerabilities,
	} {
		if len(values) > MaxCollectionSize {
			return fmt.Errorf("intelligence collection too large")
		}

		for _, value := range values {
			if !validText(value,
				MaxTitleLength, true, false) {
				return fmt.Errorf("invalid intelligence value")
			}
		}
	}

	for _, size := range []int{
		len(i.Sources),
		len(i.IOCs),
		len(i.IOAs),
		len(i.TTPs),
		len(i.Mitigations),
	} {
		if size > MaxCollectionSize {
			return fmt.Errorf("intelligence collection too large")
		}
	}

	sources := make(map[string]bool)

	for _, source := range i.Sources {
		if !validText(source.ID, 128, true, false) ||
			sources[source.ID] {
			return fmt.Errorf("invalid or duplicate source identifier")
		}

		if !validText(source.Title, 500, true, false) ||
			!validText(source.Publisher, 250, false, false) ||
			!validText(source.PublishedAt, 100, false, false) ||
			!validSourceURL(source.URL) {
			return fmt.Errorf("invalid intelligence source")
		}

		sources[source.ID] = true
	}

	seen := make(map[string]bool)

	validateItem := func(
		id string,
		description string,
		references []string,
	) error {
		if !validText(id, 128, true, false) ||
			seen[id] {
			return fmt.Errorf("invalid or duplicate intelligence identifier")
		}

		if !validText(description,
			MaxDescriptionLength, false, true) {
			return fmt.Errorf("invalid intelligence description")
		}

		if len(references) > MaxCollectionSize {
			return fmt.Errorf("too many source references")
		}

		for _, reference := range references {
			if !sources[reference] {
				return fmt.Errorf("unknown intelligence source")
			}
		}

		seen[id] = true

		return nil
	}

	for _, item := range i.IOCs {
		if !validText(item.Type, 100, true, false) ||
			!validText(item.Value,
				MaxIndicatorLength, true, false) {
			return fmt.Errorf("invalid indicator")
		}

		if err := validateItem(item.ID,
			item.Description, item.SourceIDs); err != nil {
			return err
		}
	}

	for _, item := range i.IOAs {
		if !validText(item.Name, 250, true, false) {
			return fmt.Errorf("invalid attack behavior")
		}

		if err := validateItem(item.ID,
			item.Description, item.SourceIDs); err != nil {
			return err
		}
	}

	for _, item := range i.TTPs {
		if !validText(item.TechniqueID, 32, true, false) ||
			!validText(item.Name, 250, true, false) {
			return fmt.Errorf("invalid attack technique")
		}

		if err := validateItem(item.ID,
			item.Description, item.SourceIDs); err != nil {
			return err
		}
	}

	for _, item := range i.Mitigations {
		if !validText(item.Description,
			MaxDescriptionLength, true, true) {
			return fmt.Errorf("invalid mitigation")
		}

		if err := validateItem(item.ID,
			item.Description, item.SourceIDs); err != nil {
			return err
		}
	}

	return nil
}

func (a Activity) Validate() error {
	if !idPattern.MatchString(a.ID) {
		return fmt.Errorf("invalid activity identifier")
	}

	if !validText(a.Title, 250, true, false) ||
		!validText(a.Category, 100, true, false) ||
		!validText(a.Platform, 250, false, false) ||
		!validText(a.QueryLanguage, 50, false, false) {
		return fmt.Errorf("invalid activity metadata")
	}

	for _, value := range []string{
		a.Description,
		a.Findings,
		a.Limitations,
	} {
		if !validText(value,
			MaxDescriptionLength, false, true) {
			return fmt.Errorf("invalid activity text")
		}
	}

	if !validText(a.Query, MaxQueryLength, false, true) {
		return fmt.Errorf("invalid activity query")
	}

	if !validActivityStatus(a.Status) ||
		!validDisposition(a.Disposition) {
		return fmt.Errorf("invalid activity status or disposition")
	}

	if !validTimestamp(a.CreatedAt) ||
		!validTimestamp(a.UpdatedAt) ||
		a.UpdatedAt.Before(a.CreatedAt) {
		return fmt.Errorf("invalid activity timestamps")
	}

	for _, timestamp := range []*time.Time{
		a.SearchStart,
		a.SearchEnd,
		a.ExecutedAt,
	} {
		if timestamp != nil &&
			!validTimestamp(*timestamp) {
			return fmt.Errorf("invalid activity search timestamp")
		}
	}

	if a.SearchStart != nil && a.SearchEnd != nil &&
		a.SearchEnd.Before(*a.SearchStart) {
		return fmt.Errorf("invalid search period")
	}

	return nil
}
