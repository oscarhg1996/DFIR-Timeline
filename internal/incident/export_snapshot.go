package incident

// ExportSnapshot contains the saved incident and timeline
// captured under the same application storage lock.
type ExportSnapshot struct {
	Incident VersionedIncident
	Timeline VersionedTimeline
}

func (s *Store) LoadExportSnapshotByID(
	identifier string,
) (ExportSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return ExportSnapshot{}, ErrStoreClosed
	}

	directory, err := s.resolveIncidentIDLocked(identifier)

	if err != nil {
		return ExportSnapshot{}, err
	}

	record, err := s.loadLocked(directory)

	if err != nil || record.ID != identifier {
		return ExportSnapshot{}, ErrIncidentRecoveryRequired
	}

	root, err := s.openTimelineRootLocked(identifier)

	if err != nil {
		return ExportSnapshot{}, err
	}

	defer root.Close()

	document, err := loadTimelineLocked(root, identifier)

	if err != nil {
		return ExportSnapshot{}, err
	}

	incidentVersion, err := versionedIncident(record)

	if err != nil {
		return ExportSnapshot{}, err
	}

	timelineVersion, err := versionTimeline(document)

	if err != nil {
		return ExportSnapshot{}, err
	}

	return ExportSnapshot{
		Incident: incidentVersion,
		Timeline: timelineVersion,
	}, nil
}
