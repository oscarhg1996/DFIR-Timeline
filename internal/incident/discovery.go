package incident

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const MaxStorageEntries = 10000

var (
	ErrIncidentDiscoveryFailed = errors.New(
		"unable to discover existing incidents",
	)

	ErrInvalidIncidentDirectory = errors.New(
		"invalid incident directory",
	)

	ErrDuplicateIncidentID = errors.New(
		"incident identifier already exists",
	)
)

var incidentDirectoryPattern = regexp.MustCompile(
	`^[A-Za-z0-9-]{1,48}-[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
)

// StoredIncident associates an incident with its physical directory.
type StoredIncident struct {
	Directory string
	Record    Incident
}

// List returns validated incident records from the approved root.
func (s *Store) List() ([]StoredIncident, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil, ErrStoreClosed
	}

	return s.listLocked()
}

func (s *Store) listLocked() ([]StoredIncident, error) {
	directory, err := s.root.Open(".")

	if err != nil {
		return nil, err
	}

	defer directory.Close()

	entries, err := directory.ReadDir(MaxStorageEntries + 1)

	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}

	if len(entries) > MaxStorageEntries {
		return nil, ErrIncidentDiscoveryFailed
	}

	records := make([]StoredIncident, 0)

	identifiers := make(map[string]bool)

	for _, entry := range entries {
		name := entry.Name()

		if !incidentDirectoryPattern.MatchString(name) {
			continue
		}

		record, err := s.loadLocked(name)

		if err != nil {
			return nil, fmt.Errorf(
				"%w: %w",
				ErrIncidentDiscoveryFailed,
				err,
			)
		}

		if identifiers[record.ID] {
			return nil, ErrDuplicateIncidentID
		}

		identifiers[record.ID] = true

		records = append(records, StoredIncident{
			Directory: name,
			Record:    record,
		})
	}

	return records, nil
}

// Load opens an incident from its existing directory.
func (s *Store) Load(name string) (Incident, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return Incident{}, ErrStoreClosed
	}

	return s.loadLocked(name)
}

func (s *Store) loadLocked(name string) (Incident, error) {
	if !incidentDirectoryPattern.MatchString(name) {
		return Incident{}, ErrInvalidIncidentDirectory
	}

	info, err := s.root.Lstat(name)

	if err != nil {
		return Incident{}, err
	}

	if !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return Incident{}, ErrInvalidIncidentDirectory
	}

	incidentRoot, err := s.root.OpenRoot(name)

	if err != nil {
		return Incident{}, err
	}

	defer incidentRoot.Close()

	info, err = incidentRoot.Lstat("incident.json")

	if err != nil {
		return Incident{}, err
	}

	if !info.Mode().IsRegular() {
		return Incident{}, ErrInvalidIncidentDirectory
	}

	if info.Size() > MaxIncidentFileSize {
		return Incident{}, ErrIncidentTooLarge
	}

	file, err := incidentRoot.Open("incident.json")

	if err != nil {
		return Incident{}, err
	}

	defer file.Close()

	record, err := Decode(file)

	if err != nil {
		return Incident{}, err
	}

	if !strings.HasSuffix(
		filepath.Base(name),
		"-"+record.ID,
	) {
		return Incident{}, ErrInvalidIncidentDirectory
	}

	return record, nil
}
