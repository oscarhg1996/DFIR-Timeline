package incident

import (
	"bytes"
	"errors"
	"os"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

const (
	timelineFilename      = "timeline.json"
	timelinePrevious      = "timeline.previous.json"
	timelinePending       = ".timeline-pending.json"
	timelineBackupPending = ".timeline-backup-pending.json"
)

var (
	ErrTimelineRecoveryRequired = errors.New(
		"timeline recovery required",
	)

	ErrTimelineWriteFailed = errors.New(
		"timeline persistence failed",
	)
)

// EvidenceCommitGuard authorizes the final persistence
// operation. The application server supplies this guard
// for authenticated evidence mutations.
type EvidenceCommitGuard func(commit func() error) error

type VersionedTimeline struct {
	Document     timeline.Document `json:"document"`
	VersionToken string            `json:"version_token"`
}

// openTimelineRootLocked resolves an investigation through
// the existing incident storage boundary.
func (s *Store) openTimelineRootLocked(
	identifier string,
) (*os.Root, error) {
	if s.closed {
		return nil, ErrStoreClosed
	}

	directory, err := s.resolveIncidentIDLocked(identifier)

	if err != nil {
		return nil, err
	}

	record, err := s.loadLocked(directory)

	if err != nil || record.ID != identifier {
		return nil, ErrIncidentRecoveryRequired
	}

	info, err := s.root.Lstat(directory)

	if err != nil {
		return nil, err
	}

	if !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrInvalidIncidentDirectory
	}

	return s.root.OpenRoot(directory)
}

func timelineFileExists(
	root *os.Root,
	name string,
) (bool, error) {
	info, err := root.Lstat(name)

	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	if !info.Mode().IsRegular() ||
		info.Size() > timeline.MaxDocumentSize {
		return false, ErrTimelineRecoveryRequired
	}

	return true, nil
}

func readTimelineFile(
	root *os.Root,
	name string,
	identifier string,
) (timeline.Document, error) {
	info, err := root.Lstat(name)

	if err != nil ||
		!info.Mode().IsRegular() ||
		info.Size() > timeline.MaxDocumentSize {
		return timeline.Document{}, ErrTimelineRecoveryRequired
	}

	file, err := root.Open(name)

	if err != nil {
		return timeline.Document{}, ErrTimelineRecoveryRequired
	}

	defer file.Close()

	opened, err := file.Stat()

	if err != nil ||
		!opened.Mode().IsRegular() ||
		!os.SameFile(info, opened) {
		return timeline.Document{}, ErrTimelineRecoveryRequired
	}

	document, err := timeline.Decode(file)

	if err != nil || document.IncidentID != identifier {
		return timeline.Document{}, ErrTimelineRecoveryRequired
	}

	return document, nil
}

func loadTimelineLocked(
	root *os.Root,
	identifier string,
) (timeline.Document, error) {
	// Interrupted writes require review. Never silently
	// overwrite or discard pending timeline records.
	for _, name := range []string{
		timelinePending,
		timelineBackupPending,
	} {
		exists, err := timelineFileExists(root, name)

		if err != nil || exists {
			return timeline.Document{}, ErrTimelineRecoveryRequired
		}
	}

	exists, err := timelineFileExists(
		root, timelineFilename,
	)

	if err != nil {
		return timeline.Document{}, err
	}

	if !exists {
		previous, err := timelineFileExists(
			root, timelinePrevious,
		)

		if err != nil || previous {
			return timeline.Document{}, ErrTimelineRecoveryRequired
		}

		return timeline.NewDocument(identifier)
	}

	return readTimelineFile(
		root, timelineFilename, identifier,
	)
}

func versionTimeline(
	document timeline.Document,
) (VersionedTimeline, error) {
	token, err := timeline.Version(document)

	if err != nil {
		return VersionedTimeline{}, err
	}

	return VersionedTimeline{
		Document:     document,
		VersionToken: token,
	}, nil
}

func (s *Store) LoadTimelineByID(
	identifier string,
) (VersionedTimeline, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	root, err := s.openTimelineRootLocked(identifier)

	if err != nil {
		return VersionedTimeline{}, err
	}

	defer root.Close()

	document, err := loadTimelineLocked(
		root, identifier,
	)

	if err != nil {
		return VersionedTimeline{}, err
	}

	return versionTimeline(document)
}

func persistTimeline(
	root *os.Root,
	current timeline.Document,
	next timeline.Document,
) error {
	currentData, err := timeline.Encode(current)

	if err != nil {
		return err
	}

	nextData, err := timeline.Encode(next)

	if err != nil {
		return err
	}

	if bytes.Equal(currentData, nextData) {
		return nil
	}

	exists, err := timelineFileExists(
		root, timelineFilename,
	)

	if err != nil {
		return err
	}

	if exists || current.Revision == 0 {
		if _, err := timelineFileExists(
			root, timelinePrevious,
		); err != nil {
			return err
		}

		if err := writeExclusive(
			root,
			timelineBackupPending,
			currentData,
		); err != nil {
			return errors.Join(
				ErrTimelineWriteFailed, err,
			)
		}

		if err := root.Rename(
			timelineBackupPending,
			timelinePrevious,
		); err != nil {
			return errors.Join(
				ErrTimelineWriteFailed, err,
			)
		}
	}

	if err := writeExclusive(
		root,
		timelinePending,
		nextData,
	); err != nil {
		return errors.Join(
			ErrTimelineWriteFailed, err,
		)
	}

	if err := root.Rename(
		timelinePending,
		timelineFilename,
	); err != nil {
		return errors.Join(
			ErrTimelineWriteFailed, err,
		)
	}

	return nil
}

func (s *Store) mutateTimeline(
	identifier string,
	expectedRevision uint64,
	expectedVersion string,
	mutate func(timeline.Document) (timeline.Document, error),
) (VersionedTimeline, error) {
	return s.mutateTimelineWithRoot(
		identifier,
		expectedRevision,
		expectedVersion,
		func(_ *os.Root, current timeline.Document) (timeline.Document, error) {
			return mutate(current)
		},
	)
}

func (s *Store) mutateTimelineWithRoot(
	identifier string,
	expectedRevision uint64,
	expectedVersion string,
	mutate func(*os.Root, timeline.Document) (timeline.Document, error),
	guards ...EvidenceCommitGuard,
) (VersionedTimeline, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	root, err := s.openTimelineRootLocked(identifier)

	if err != nil {
		return VersionedTimeline{}, err
	}

	defer root.Close()

	current, err := loadTimelineLocked(
		root, identifier,
	)

	if err != nil {
		return VersionedTimeline{}, err
	}

	token, err := timeline.Version(current)

	if err != nil {
		return VersionedTimeline{}, err
	}

	if current.Revision != expectedRevision ||
		expectedVersion == "" ||
		token != expectedVersion {
		return VersionedTimeline{}, timeline.ErrTimelineConflict
	}

	next, err := mutate(root, current)

	if err != nil {
		return VersionedTimeline{}, err
	}

	result, err := versionTimeline(next)

	if err != nil {
		return VersionedTimeline{}, err
	}

	commit := func() error {
		return persistTimeline(root, current, next)
	}

	if len(guards) > 1 {
		return VersionedTimeline{}, ErrEvidenceAccessExpired
	}

	if len(guards) == 1 {
		if guards[0] == nil {
			return VersionedTimeline{}, ErrEvidenceAccessExpired
		}

		if err := guards[0](commit); err != nil {
			return VersionedTimeline{}, err
		}
	} else {
		if err := commit(); err != nil {
			return VersionedTimeline{}, err
		}
	}

	return result, nil
}

func (s *Store) AddEventByID(
	identifier string,
	expectedRevision uint64,
	expectedVersion string,
	input timeline.EventInput,
	investigator profile.Investigator,
) (VersionedTimeline, error) {
	if input.Attachments != nil {
		return VersionedTimeline{}, timeline.ErrInvalidAttachment
	}

	return s.mutateTimeline(
		identifier,
		expectedRevision,
		expectedVersion,
		func(current timeline.Document) (
			timeline.Document, error,
		) {
			return current.Add(
				expectedRevision,
				input,
				investigator,
				time.Now(),
			)
		},
	)
}

func (s *Store) EditEventByID(
	identifier string,
	expectedRevision uint64,
	expectedVersion string,
	eventID string,
	eventRevision uint64,
	input timeline.EventInput,
	investigator profile.Investigator,
) (VersionedTimeline, error) {
	if input.Attachments != nil {
		return VersionedTimeline{}, timeline.ErrInvalidAttachment
	}

	return s.mutateTimeline(
		identifier,
		expectedRevision,
		expectedVersion,
		func(current timeline.Document) (
			timeline.Document, error,
		) {
			return current.Edit(
				expectedRevision,
				eventID,
				eventRevision,
				input,
				investigator,
				time.Now(),
			)
		},
	)
}

func (s *Store) DeleteEventByID(
	identifier string,
	expectedRevision uint64,
	expectedVersion string,
	eventID string,
	eventRevision uint64,
	confirm bool,
	investigator profile.Investigator,
) (VersionedTimeline, error) {
	return s.mutateTimeline(
		identifier,
		expectedRevision,
		expectedVersion,
		func(current timeline.Document) (
			timeline.Document, error,
		) {
			return current.Delete(
				expectedRevision,
				eventID,
				eventRevision,
				confirm,
				investigator,
				time.Now(),
			)
		},
	)
}
