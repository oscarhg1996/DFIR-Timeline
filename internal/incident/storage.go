package incident

import (
	"errors"
	"fmt"
	"os"
	"sync"
)

var (
	ErrStorageUnavailable = errors.New(
		"incident storage unavailable",
	)

	ErrIncidentWriteFailed = errors.New(
		"incident could not be persisted",
	)

	ErrStoreClosed = errors.New(
		"incident storage is closed",
	)
)

// Store manages an explicitly approved incident storage root.
type Store struct {
	mu     sync.Mutex
	root   *os.Root
	closed bool
}

// OpenStore opens an existing approved storage directory.
// The caller is responsible for obtaining user approval.
func OpenStore(directory string) (*Store, error) {
	if err := validateStorageLocation(directory); err != nil {
		return nil, err
	}

	info, err := os.Lstat(directory)

	if err != nil {
		return nil, fmt.Errorf(
			"%w: %w",
			ErrStorageUnavailable,
			err,
		)
	}

	if !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrInvalidStorageLocation
	}

	root, err := os.OpenRoot(directory)

	if err != nil {
		return nil, fmt.Errorf(
			"%w: %w",
			ErrStorageUnavailable,
			err,
		)
	}

	return &Store{
		root: root,
	}, nil
}

// Close releases the storage root.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil
	}

	s.closed = true

	return s.root.Close()
}

// Create persists a new incident after checking for duplicates.
func (s *Store) Create(record Incident) (string, error) {
	return s.create(record, false)
}

// CreateSeparate permits a metadata duplicate after explicit
// investigator confirmation. Internal identifiers must remain unique.
func (s *Store) CreateSeparate(record Incident) (string, error) {
	return s.create(record, true)
}

// create serializes discovery, duplicate validation and persistence.
func (s *Store) create(
	record Incident,
	allowDuplicate bool,
) (string, error) {
	return s.createWithApproval(
		record, allowDuplicate, "",
	)
}

// CreateWithApproval validates a specific duplicate
// conflict fingerprint before persisting an incident.
func (s *Store) CreateWithApproval(
	record Incident,
	fingerprint string,
) (string, error) {
	return s.createWithApproval(
		record, false, fingerprint,
	)
}

func (s *Store) createWithApproval(
	record Incident,
	allowDuplicate bool,
	fingerprint string,
) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return "", ErrStoreClosed
	}

	name, err := DirectoryName(record)

	if err != nil {
		return "", err
	}

	data, err := Encode(record)

	if err != nil {
		return "", err
	}

	existing, err := s.listLocked()

	if err != nil {
		return "", err
	}

	records := make([]Incident, 0, len(existing))

	for _, stored := range existing {
		if stored.Directory == name {
			return "", ErrIncidentDirectoryExists
		}

		if stored.Record.ID == record.ID {
			return "", ErrDuplicateIncidentID
		}

		records = append(records, stored.Record)
	}

	if !allowDuplicate {
		matches := FindDuplicates(record, records)

		if len(matches) == 0 {
			if fingerprint != "" {
				return "", &DuplicateError{
					Matches: matches,
				}
			}
		} else {
			expectedFingerprint, err := DuplicateFingerprint(
				record, matches,
			)

			if err != nil {
				return "", err
			}

			if fingerprint != expectedFingerprint {
				return "", &DuplicateError{
					Matches:     matches,
					Fingerprint: expectedFingerprint,
					SuggestedTitle: SuggestDatedTitle(
						record.Metadata.Title,
						record.CreatedAt,
					),
				}
			}
		}
	}

	if err := s.root.Mkdir(name, 0700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", ErrIncidentDirectoryExists
		}

		return "", fmt.Errorf(
			"%w: %w",
			ErrIncidentWriteFailed,
			err,
		)
	}

	incidentRoot, err := s.root.OpenRoot(name)

	if err != nil {
		return "", fmt.Errorf(
			"%w: %w",
			ErrIncidentWriteFailed,
			err,
		)
	}

	defer incidentRoot.Close()

	for _, directory := range []string{
		"evidence",
		"reports",
		"recovery",
	} {
		if err := incidentRoot.Mkdir(
			directory,
			0700,
		); err != nil {
			return "", fmt.Errorf(
				"%w: %w",
				ErrIncidentWriteFailed,
				err,
			)
		}
	}

	file, err := incidentRoot.OpenFile(
		"incident.json",
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0600,
	)

	if err != nil {
		return "", fmt.Errorf(
			"%w: %w",
			ErrIncidentWriteFailed,
			err,
		)
	}

	defer file.Close()

	if _, err := file.Write(data); err != nil {
		return "", fmt.Errorf(
			"%w: %w",
			ErrIncidentWriteFailed,
			err,
		)
	}

	if err := file.Sync(); err != nil {
		return "", fmt.Errorf(
			"%w: %w",
			ErrIncidentWriteFailed,
			err,
		)
	}

	if err := file.Close(); err != nil {
		return "", fmt.Errorf(
			"%w: %w",
			ErrIncidentWriteFailed,
			err,
		)
	}

	return name, nil
}
