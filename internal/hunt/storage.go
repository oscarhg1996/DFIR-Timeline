package hunt

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

var (
	ErrStoreClosed      = errors.New("hunt storage is closed")
	ErrHuntExists       = errors.New("hunt already exists")
	ErrHuntNotFound     = errors.New("hunt not found")
	ErrRevisionConflict = errors.New("hunt revision conflict")
	ErrInvalidStorage   = errors.New("invalid hunt storage")
)

type Store struct {
	mu     sync.Mutex
	root   *os.Root
	closed bool
}

// OpenStore opens an existing, explicitly approved directory.
func OpenStore(directory string) (*Store, error) {
	if !filepath.IsAbs(directory) ||
		filepath.Clean(directory) != directory ||
		filepath.Dir(directory) == directory {
		return nil, ErrInvalidStorage
	}

	info, err := os.Lstat(directory)

	if err != nil {
		return nil, err
	}

	if !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrInvalidStorage
	}

	root, err := os.OpenRoot(directory)

	if err != nil {
		return nil, err
	}

	return &Store{root: root}, nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil
	}

	s.closed = true

	return s.root.Close()
}

func writeExclusive(
	root *os.Root,
	name string,
	data []byte,
) error {
	file, err := root.OpenFile(
		name,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0600,
	)

	if err != nil {
		return err
	}

	written, writeErr := file.Write(data)

	if writeErr == nil && written != len(data) {
		writeErr = io.ErrShortWrite
	}

	var syncErr error

	if writeErr == nil {
		syncErr = file.Sync()
	}

	closeErr := file.Close()

	return errors.Join(writeErr, syncErr, closeErr)
}

func runCommitGuard(
	guards []EvidenceCommitGuard,
	commit func() error,
) error {
	if len(guards) == 0 {
		return commit()
	}

	if len(guards) != 1 || guards[0] == nil {
		return ErrInvalidStorage
	}

	return guards[0](commit)
}

func (s *Store) Create(
	record Hunt,
	guards ...EvidenceCommitGuard,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return runCommitGuard(guards, func() error {
		return s.createLocked(record)
	})
}

func (s *Store) createLocked(record Hunt) error {

	if s.closed {
		return ErrStoreClosed
	}

	if record.Revision != 1 {
		return ErrRevisionConflict
	}

	data, err := Encode(record)

	if err != nil {
		return err
	}

	if err := s.root.Mkdir(record.ID, 0700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return ErrHuntExists
		}

		return err
	}

	root, err := s.root.OpenRoot(record.ID)

	if err != nil {
		return err
	}

	defer root.Close()

	for _, directory := range []string{
		"evidence",
		"reports",
		"recovery",
	} {
		if err := root.Mkdir(directory, 0700); err != nil {
			return err
		}
	}

	if err := writeExclusive(root, "hunt.json", data); err != nil {
		return err
	}

	// The authoritative hunt already exists. Audit failure
	// must not incorrectly report that creation failed.
	if err := appendAudit(
		root, record, "hunt_created", "", 0,
	); err != nil {
		log.Print("Hunt saved, but audit maintenance failed.")
	}

	return nil
}

func (s *Store) openHuntRoot(id string) (*os.Root, error) {
	if !idPattern.MatchString(id) {
		return nil, ErrHuntNotFound
	}

	info, err := s.root.Lstat(id)

	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrHuntNotFound
	}

	if err != nil {
		return nil, err
	}

	if !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrInvalidStorage
	}

	return openCheckedDirectory(s.root, id)
}

func readHunt(root *os.Root, id string) (Hunt, error) {
	info, err := root.Lstat("hunt.json")

	if err != nil {
		return Hunt{}, err
	}

	if !info.Mode().IsRegular() {
		return Hunt{}, ErrInvalidStorage
	}

	file, err := root.Open("hunt.json")

	if err != nil {
		return Hunt{}, err
	}

	defer file.Close()

	actual, err := file.Stat()

	if err != nil ||
		!actual.Mode().IsRegular() ||
		!os.SameFile(info, actual) ||
		actual.Size() > MaxHuntFileSize {
		return Hunt{}, ErrInvalidStorage
	}

	record, err := Decode(file)

	if err != nil {
		return Hunt{}, err
	}

	if record.ID != id {
		return Hunt{}, ErrInvalidStorage
	}

	return record, nil
}

func (s *Store) getLocked(id string) (Hunt, error) {
	root, err := s.openHuntRoot(id)

	if err != nil {
		return Hunt{}, err
	}

	defer root.Close()

	return readHunt(root, id)
}

func (s *Store) Get(id string) (Hunt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return Hunt{}, ErrStoreClosed
	}

	return s.getLocked(id)
}

func (s *Store) List() ([]Hunt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil, ErrStoreClosed
	}

	directory, err := s.root.Open(".")

	if err != nil {
		return nil, err
	}

	defer directory.Close()

	records := make([]Hunt, 0)

	for {
		entries, readErr := directory.ReadDir(128)

		for _, entry := range entries {
			if !idPattern.MatchString(entry.Name()) {
				continue
			}

			record, err := s.getLocked(entry.Name())

			if err != nil {
				return nil, fmt.Errorf(
					"unable to load hunt record: %w",
					err,
				)
			}

			records = append(records, record)
		}

		if errors.Is(readErr, io.EOF) {
			break
		}

		if readErr != nil {
			return nil, readErr
		}
	}

	sort.Slice(records, func(i, j int) bool {
		if records[i].UpdatedAt.Equal(records[j].UpdatedAt) {
			return records[i].ID < records[j].ID
		}

		return records[i].UpdatedAt.After(
			records[j].UpdatedAt,
		)
	})

	return records, nil
}

// Update replaces a record only when its revision is current.
// Application-generated identity and creation time are preserved.
func (s *Store) Update(
	record Hunt,
	guards ...EvidenceCommitGuard,
) (Hunt, error) {
	return s.UpdateWithAction(record, "", guards...)
}

func (s *Store) UpdateWithAction(
	record Hunt,
	action string, guards ...EvidenceCommitGuard,
) (Hunt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var saved Hunt

	err := runCommitGuard(guards, func() error {
		var commitErr error

		saved, commitErr = s.updateLocked(
			record, action, "", 0,
		)

		return commitErr
	})

	if err != nil {
		return Hunt{}, err
	}

	return saved, nil
}

func (s *Store) updateLocked(
	record Hunt,
	action string,
	activityID string,
	restoredFrom uint64,
) (Hunt, error) {

	if s.closed {
		return Hunt{}, ErrStoreClosed
	}

	root, err := s.openHuntRoot(record.ID)

	if err != nil {
		return Hunt{}, err
	}

	defer root.Close()

	current, err := readHunt(root, record.ID)

	if err != nil {
		return Hunt{}, err
	}

	if record.Revision != current.Revision ||
		current.Revision == ^uint64(0) {
		return Hunt{}, ErrRevisionConflict
	}

	if action == "" {
		action, activityID = classifyHuntUpdate(current, record)
	}

	record.Metadata.Investigator = current.Metadata.Investigator
	record.SchemaVersion = current.SchemaVersion
	record.CreatedAt = current.CreatedAt
	record.Revision = current.Revision + 1
	record.UpdatedAt = time.Now().UTC()

	if record.UpdatedAt.Before(current.UpdatedAt) {
		record.UpdatedAt = current.UpdatedAt
	}

	data, err := Encode(record)

	if err != nil {
		return Hunt{}, err
	}

	identifier, err := generateID()

	if err != nil {
		return Hunt{}, err
	}

	if err := preserveRevision(root, current); err != nil {
		return Hunt{}, err
	}

	temporaryName := ".pending-" + identifier + ".json"

	if err := writeExclusive(
		root, temporaryName, data,
	); err != nil {
		return Hunt{}, err
	}

	// Retain the pending file if replacement fails.
	if err := root.Rename(
		temporaryName, "hunt.json",
	); err != nil {
		return Hunt{}, err
	}

	// Post-commit maintenance cannot undo a successful save.
	// Retention failures preserve recovery files.
	if err := appendAudit(
		root, record, action, activityID, restoredFrom,
	); err != nil {
		log.Print("Hunt saved, but audit maintenance failed.")
	}

	if err := enforceRecoveryRetention(root, record); err != nil {
		log.Print("Hunt saved, but recovery retention was incomplete.")
	}

	return record, nil
}
