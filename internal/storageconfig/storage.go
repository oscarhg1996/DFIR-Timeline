package storageconfig

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
)

type Store struct {
	mu        sync.Mutex
	directory string
}

func NewStore(directory string) (*Store, error) {
	if !filepath.IsAbs(directory) ||
		filepath.Clean(directory) != directory {
		return nil, ErrInvalidConfig
	}

	return &Store{
		directory: directory,
	}, nil
}

func (s *Store) Load() (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	directoryInfo, err := os.Lstat(s.directory)

	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}

	if err != nil {
		return Config{}, err
	}

	if !directoryInfo.IsDir() ||
		directoryInfo.Mode()&os.ModeSymlink != 0 {
		return Config{}, ErrInvalidConfig
	}

	root, err := os.OpenRoot(s.directory)

	if err != nil {
		return Config{}, err
	}

	defer root.Close()

	info, err := root.Lstat("storage.json")

	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}

	if err != nil {
		return Config{}, err
	}

	if !info.Mode().IsRegular() ||
		info.Size() > MaxConfigSize {
		return Config{}, ErrInvalidConfig
	}

	file, err := root.Open("storage.json")

	if err != nil {
		return Config{}, err
	}

	defer file.Close()

	openedInfo, err := file.Stat()

	if err != nil {
		return Config{}, err
	}

	if !openedInfo.Mode().IsRegular() ||
		!os.SameFile(info, openedInfo) {
		return Config{}, ErrInvalidConfig
	}

	data, err := io.ReadAll(
		io.LimitReader(file, MaxConfigSize+1),
	)

	if err != nil {
		return Config{}, err
	}

	return Decode(data)
}

func (s *Store) Save(config Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := Encode(config)

	if err != nil {
		return err
	}

	// The application configuration directory must already
	// exist. This store does not provision arbitrary paths.
	info, err := os.Lstat(s.directory)

	if err != nil {
		return err
	}

	if !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return ErrInvalidConfig
	}

	root, err := os.OpenRoot(s.directory)

	if err != nil {
		return err
	}

	defer root.Close()

	existing, err := root.Lstat("storage.json")

	if err == nil {
		if !existing.Mode().IsRegular() {
			return ErrInvalidConfig
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	temporary, err := os.CreateTemp(
		s.directory,
		".storage-*.tmp",
	)

	if err != nil {
		return err
	}

	temporaryPath := temporary.Name()
	temporaryName := filepath.Base(temporaryPath)

	defer root.Remove(temporaryName)
	defer temporary.Close()

	createdInfo, err := temporary.Stat()

	if err != nil {
		return err
	}

	rootedInfo, err := root.Lstat(temporaryName)

	if err != nil {
		return err
	}

	if !rootedInfo.Mode().IsRegular() ||
		!os.SameFile(createdInfo, rootedInfo) {
		return ErrInvalidConfig
	}

	if _, err := temporary.Write(data); err != nil {
		return err
	}

	if err := temporary.Sync(); err != nil {
		return err
	}

	if err := temporary.Close(); err != nil {
		return err
	}

	return root.Rename(
		temporaryName,
		"storage.json",
	)
}
