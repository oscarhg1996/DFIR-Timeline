package hunt

import (
	"errors"
	"strings"
	"time"
)

var ErrActivityNotFound = errors.New(
	"hunting activity not found",
)

// ActivityInput contains analyst-controlled fields.
type ActivityInput struct {
	Title         string         `json:"title"`
	Category      string         `json:"category"`
	Platform      string         `json:"platform"`
	Description   string         `json:"description"`
	QueryLanguage string         `json:"query_language"`
	Query         string         `json:"query"`
	Status        ActivityStatus `json:"status"`
	Disposition   Disposition    `json:"disposition"`
	SearchStart   *time.Time     `json:"search_start"`
	SearchEnd     *time.Time     `json:"search_end"`
	ExecutedAt    *time.Time     `json:"executed_at"`
	ResultCount   *uint64        `json:"result_count"`
	Findings      string         `json:"findings"`
	Limitations   string         `json:"limitations"`
}

func utcTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}

	normalized := value.UTC()

	return &normalized
}

func copyCount(value *uint64) *uint64 {
	if value == nil {
		return nil
	}

	count := *value

	return &count
}

func buildActivity(
	input ActivityInput,
	id string,
	createdAt time.Time,
	updatedAt time.Time,
) (Activity, error) {
	status := input.Status

	if status == "" {
		status = ActivityPending
	}

	disposition := input.Disposition

	if disposition == "" {
		disposition = DispositionNotAssessed
	}

	record := Activity{
		ID:            id,
		Title:         strings.TrimSpace(input.Title),
		Category:      strings.TrimSpace(input.Category),
		Platform:      strings.TrimSpace(input.Platform),
		Description:   input.Description,
		QueryLanguage: strings.TrimSpace(input.QueryLanguage),
		Query:         input.Query,
		Status:        status,
		Disposition:   disposition,
		SearchStart:   utcTime(input.SearchStart),
		SearchEnd:     utcTime(input.SearchEnd),
		ExecutedAt:    utcTime(input.ExecutedAt),
		ResultCount:   copyCount(input.ResultCount),
		Findings:      input.Findings,
		Limitations:   input.Limitations,
		CreatedAt:     createdAt,
		UpdatedAt:     updatedAt,
	}

	if err := record.Validate(); err != nil {
		return Activity{}, err
	}

	return record, nil
}

// NewActivity creates an independent hunting activity.
func NewActivity(input ActivityInput) (Activity, error) {
	id, err := generateID()

	if err != nil {
		return Activity{}, err
	}

	now := time.Now().UTC()

	return buildActivity(input, id, now, now)
}

// AddActivity appends an analyst-defined hunting activity.
func (s *Store) AddActivity(
	huntID string,
	revision uint64,
	input ActivityInput, guards ...EvidenceCommitGuard,
) (Hunt, error) {
	record, err := s.Get(huntID)

	if err != nil {
		return Hunt{}, err
	}

	if record.Revision != revision {
		return Hunt{}, ErrRevisionConflict
	}

	activity, err := NewActivity(input)

	if err != nil {
		return Hunt{}, err
	}

	record.Activities = append(
		record.Activities,
		activity,
	)

	return s.Update(record, guards...)
}

// UpdateActivity preserves the original activity identity
// and creation timestamp.
func (s *Store) UpdateActivity(
	huntID string,
	revision uint64,
	activityID string,
	input ActivityInput, guards ...EvidenceCommitGuard,
) (Hunt, error) {
	if !idPattern.MatchString(activityID) {
		return Hunt{}, ErrActivityNotFound
	}

	record, err := s.Get(huntID)

	if err != nil {
		return Hunt{}, err
	}

	if record.Revision != revision {
		return Hunt{}, ErrRevisionConflict
	}

	for index, current := range record.Activities {
		if current.ID != activityID {
			continue
		}

		now := time.Now().UTC()

		if now.Before(current.UpdatedAt) {
			now = current.UpdatedAt
		}

		updated, err := buildActivity(
			input,
			current.ID,
			current.CreatedAt,
			now,
		)

		if err != nil {
			return Hunt{}, err
		}

		updated.Evidence = current.Evidence

		record.Activities[index] = updated

		return s.Update(record, guards...)
	}

	return Hunt{}, ErrActivityNotFound
}
