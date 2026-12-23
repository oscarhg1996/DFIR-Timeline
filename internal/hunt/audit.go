package hunt

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"time"
)

const MaxAuditFileSize = 16 * 1024 * 1024

type AuditEntry struct {
	Timestamp    time.Time `json:"timestamp"`
	Investigator string    `json:"investigator"`
	Action       string    `json:"action"`
	ActivityID   string    `json:"activity_id,omitempty"`
	Revision     uint64    `json:"revision"`
	RestoredFrom uint64    `json:"restored_from,omitempty"`
}

func appendAudit(
	root *os.Root,
	record Hunt,
	action string,
	activityID string,
	restoredFrom uint64,
) error {
	entry := AuditEntry{
		Timestamp:    record.UpdatedAt,
		Investigator: record.Metadata.Investigator,
		Action:       action,
		ActivityID:   activityID,
		Revision:     record.Revision,
		RestoredFrom: restoredFrom,
	}

	data, err := json.Marshal(entry)

	if err != nil {
		return err
	}

	data = append(data, '\n')

	info, err := root.Lstat("audit.jsonl")

	if err == nil {
		if !info.Mode().IsRegular() ||
			info.Size()+int64(len(data)) > MaxAuditFileSize {
			return ErrInvalidStorage
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	file, err := root.OpenFile(
		"audit.jsonl",
		os.O_CREATE|os.O_APPEND|os.O_WRONLY,
		0600,
	)

	if err != nil {
		return err
	}

	opened, err := file.Stat()

	if err != nil ||
		!opened.Mode().IsRegular() ||
		(info != nil && !os.SameFile(info, opened)) {

		file.Close()
		return ErrInvalidStorage
	}

	written, writeErr := file.Write(data)

	if writeErr == nil && written != len(data) {
		writeErr = io.ErrShortWrite
	}

	var syncErr error

	if writeErr == nil {
		syncErr = file.Sync()
	}

	return errors.Join(writeErr, syncErr, file.Close())
}

func classifyHuntUpdate(
	previous Hunt,
	current Hunt,
) (string, string) {
	if !reflect.DeepEqual(
		previous.Intelligence, current.Intelligence,
	) {
		return "intelligence_updated", ""
	}

	if previous.Metadata != current.Metadata {
		return "metadata_updated", ""
	}

	if previous.Assessment != current.Assessment {
		return "assessment_updated", ""
	}

	oldActivities := make(map[string]Activity)

	for _, activity := range previous.Activities {
		oldActivities[activity.ID] = activity
	}

	for _, activity := range current.Activities {
		old, exists := oldActivities[activity.ID]

		if !exists {
			return "activity_created", activity.ID
		}

		if !reflect.DeepEqual(old, activity) {
			if old.Status != ActivityCompleted &&
				activity.Status == ActivityCompleted {
				return "activity_completed", activity.ID
			}

			return "activity_updated", activity.ID
		}
	}

	return "hunt_updated", ""
}

func (s *Store) ListAudit(
	identifier string,
) ([]AuditEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil, ErrStoreClosed
	}

	root, err := s.openHuntRoot(identifier)

	if err != nil {
		return nil, err
	}

	defer root.Close()

	results := make([]AuditEntry, 0)

	info, err := root.Lstat("audit.jsonl")

	if errors.Is(err, os.ErrNotExist) {
		return results, nil
	}

	if err != nil {
		return nil, err
	}

	if !info.Mode().IsRegular() ||
		info.Size() > MaxAuditFileSize {
		return nil, ErrInvalidStorage
	}

	file, err := root.Open("audit.jsonl")

	if err != nil {
		return nil, err
	}

	defer file.Close()

	actual, err := file.Stat()

	if err != nil || !os.SameFile(info, actual) {
		return nil, ErrInvalidStorage
	}

	scanner := bufio.NewScanner(
		io.LimitReader(file, MaxAuditFileSize+1),
	)

	scanner.Buffer(make([]byte, 4096), 32768)

	for scanner.Scan() {
		var entry AuditEntry

		if err := json.Unmarshal(
			scanner.Bytes(), &entry,
		); err != nil {
			return nil, ErrInvalidStorage
		}

		if entry.Revision == 0 ||
			entry.Action == "" ||
			!validTimestamp(entry.Timestamp) {
			return nil, ErrInvalidStorage
		}

		results = append(results, entry)
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return results, nil
}
