package incident

import (
	"errors"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	ErrIncidentNotFound = errors.New(
		"incident not found",
	)

	ErrIncidentRecoveryRequired = errors.New(
		"incident recovery inspection required",
	)

	ErrIncidentIdentityConflict = errors.New(
		"multiple directories share an incident identifier",
	)
)

var catalogIDPattern = regexp.MustCompile(
	`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
)

const (
	CatalogAvailable        = "available"
	CatalogRecoveryRequired = "recovery_required"
	CatalogIdentityConflict = "identity_conflict"
)

// CatalogEntry contains investigation discovery information.
// Physical storage paths are deliberately excluded.
type CatalogEntry struct {
	ID         string     `json:"incident_id"`
	State      string     `json:"state"`
	Title      string     `json:"title,omitempty"`
	CaseNumber string     `json:"case_number,omitempty"`
	Severity   Severity   `json:"severity,omitempty"`
	Status     Status     `json:"status,omitempty"`
	Revision   uint64     `json:"revision,omitempty"`
	UpdatedAt  *time.Time `json:"updated_at,omitempty"`
}

// incidentDirectoriesLocked returns recognized directory names
// without requiring each incident record to be readable.
func (s *Store) incidentDirectoriesLocked() ([]string, error) {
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

	names := make([]string, 0)

	for _, entry := range entries {
		if incidentDirectoryPattern.MatchString(entry.Name()) {
			names = append(names, entry.Name())
		}
	}

	sort.Strings(names)

	return names, nil
}

// Catalog discovers available investigations and investigations
// requiring recovery without exposing physical directory paths.
func (s *Store) Catalog() ([]CatalogEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil, ErrStoreClosed
	}

	names, err := s.incidentDirectoriesLocked()

	if err != nil {
		return nil, err
	}

	counts := make(map[string]int)

	for _, name := range names {
		identifier := name[len(name)-36:]
		counts[identifier]++
	}

	catalog := make([]CatalogEntry, 0, len(counts))

	reported := make(map[string]bool)

	for _, name := range names {
		identifier := name[len(name)-36:]

		if reported[identifier] {
			continue
		}

		reported[identifier] = true

		entry := CatalogEntry{
			ID:    identifier,
			State: CatalogRecoveryRequired,
		}

		if counts[identifier] > 1 {
			entry.State = CatalogIdentityConflict
			catalog = append(catalog, entry)
			continue
		}

		record, err := s.loadLocked(name)

		if err == nil {
			updatedAt := record.UpdatedAt

			entry.State = CatalogAvailable
			entry.Title = record.Metadata.Title
			entry.CaseNumber = record.Metadata.CaseNumber
			entry.Severity = record.Metadata.Severity
			entry.Status = record.Metadata.Status
			entry.Revision = record.Revision
			entry.UpdatedAt = &updatedAt
		}

		catalog = append(catalog, entry)
	}

	sort.Slice(catalog, func(i, j int) bool {
		return catalog[i].ID < catalog[j].ID
	})

	return catalog, nil
}

// resolveIncidentIDLocked maps a validated UUID to exactly
// one recognized storage entry.
func (s *Store) resolveIncidentIDLocked(
	identifier string,
) (string, error) {
	if !catalogIDPattern.MatchString(identifier) {
		return "", ErrInvalidID
	}

	names, err := s.incidentDirectoriesLocked()

	if err != nil {
		return "", err
	}

	matched := ""

	for _, name := range names {
		if !strings.HasSuffix(name, "-"+identifier) {
			continue
		}

		if matched != "" {
			return "", ErrIncidentIdentityConflict
		}

		matched = name
	}

	if matched == "" {
		return "", ErrIncidentNotFound
	}

	return matched, nil
}

// LoadByID retrieves an incident and its version token
// using its UUID instead of a browser-supplied path.
func (s *Store) LoadByID(
	identifier string,
) (VersionedIncident, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return VersionedIncident{}, ErrStoreClosed
	}

	name, err := s.resolveIncidentIDLocked(identifier)

	if err != nil {
		return VersionedIncident{}, err
	}

	record, err := s.loadLocked(name)

	if err != nil {
		return VersionedIncident{},
			ErrIncidentRecoveryRequired
	}

	return versionedIncident(record)
}
