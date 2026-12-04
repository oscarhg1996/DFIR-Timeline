package diagnostics

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sync"
	"time"
)

const (
	maxFileSize   int64 = 5 * 1024 * 1024
	retainedFiles       = 5
)

type Event string

const (
	ApplicationStarted         Event = "application_started"
	ApplicationStopped         Event = "application_stopped"
	ApplicationRestart         Event = "application_restart"
	ApplicationFailed          Event = "application_failed"
	StorageUnavailable         Event = "storage_unavailable"
	DiagnosticExported         Event = "diagnostic_exported"
	ListenerFailed             Event = "listener_failed"
	ServerInitializationFailed Event = "server_initialization_failed"
	BrowserLaunchFailed        Event = "browser_launch_failed"
	AuthenticationSetupFailed  Event = "authentication_setup_failed"
	ProfileStorageFailed       Event = "profile_storage_failed"
	EvidenceOperationFailed    Event = "evidence_operation_failed"
	PDFExportFailed            Event = "pdf_export_failed"
	QuickInputFailed           Event = "quick_input_failed"
	DiagnosticExportFailed     Event = "diagnostic_export_failed"
)

func validEvent(event Event) bool {
	switch event {
	case ApplicationStarted,
		ApplicationStopped,
		ApplicationRestart,
		ApplicationFailed,
		StorageUnavailable,
		DiagnosticExported,
		ListenerFailed,
		ServerInitializationFailed,
		BrowserLaunchFailed,
		AuthenticationSetupFailed,
		ProfileStorageFailed,
		EvidenceOperationFailed,
		PDFExportFailed,
		QuickInputFailed,
		DiagnosticExportFailed:
		return true
	default:
		return false
	}
}

var versionPattern = regexp.MustCompile(
	`^[0-9]{1,5}\.[0-9]{1,5}\.[0-9]{1,5}(-dev)?$`,
)

type record struct {
	Timestamp    string `json:"timestamp"`
	Version      string `json:"version"`
	OS           string `json:"os"`
	Architecture string `json:"architecture"`
	Event        Event  `json:"event"`
}

type Logger struct {
	mu        sync.Mutex
	directory string
	version   string
	limit     int64
	lock      *os.File
	closed    bool
}

func New(configDirectory, version string) (*Logger, error) {
	return newLogger(configDirectory, version, maxFileSize)
}

func newLogger(
	configDirectory, version string,
	limit int64,
) (*Logger, error) {
	if !versionPattern.MatchString(version) || limit <= 0 {
		return nil, errors.New("invalid diagnostic configuration")
	}

	directory := filepath.Join(configDirectory, "diagnostics")

	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, errors.New("diagnostic directory unavailable")
	}

	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("invalid diagnostic directory")
	}

	lockPath := filepath.Join(directory, ".writer.lock")

	if info, err := os.Lstat(lockPath); err == nil {
		if !info.Mode().IsRegular() {
			return nil, errors.New("invalid diagnostic lock")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("diagnostic lock unavailable")
	}

	lock, err := acquireWriterLock(lockPath)

	if err != nil {
		return nil, errors.New("diagnostic writer unavailable")
	}

	return &Logger{
		directory: directory,
		version:   version,
		limit:     limit,
		lock:      lock,
	}, nil
}

func (l *Logger) path(index int) string {
	return filepath.Join(
		l.directory,
		fmt.Sprintf("diagnostic-%d.jsonl", index),
	)
}

func regularSize(path string) (int64, error) {
	info, err := os.Lstat(path)

	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}

	if err != nil {
		return 0, err
	}

	if !info.Mode().IsRegular() {
		return 0, errors.New("invalid diagnostic file")
	}

	return info.Size(), nil
}

func (l *Logger) rotate() error {
	for i := 0; i < retainedFiles; i++ {
		if _, err := regularSize(l.path(i)); err != nil {
			return err
		}
	}

	if err := os.Remove(l.path(retainedFiles - 1)); err != nil &&
		!errors.Is(err, os.ErrNotExist) {
		return err
	}

	for i := retainedFiles - 2; i >= 0; i-- {
		err := os.Rename(l.path(i), l.path(i+1))

		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}

	return nil
}

func (l *Logger) Record(event Event) error {
	if !validEvent(event) {
		return errors.New("invalid diagnostic event")
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.closed {
		return errors.New("diagnostic logger closed")
	}

	data, err := json.Marshal(record{
		Timestamp:    time.Now().UTC().Format(time.RFC3339Nano),
		Version:      l.version,
		OS:           runtime.GOOS,
		Architecture: runtime.GOARCH,
		Event:        event,
	})

	if err != nil {
		return err
	}

	data = append(data, '\n')

	if int64(len(data)) > l.limit {
		return errors.New("diagnostic record exceeds limit")
	}

	size, err := regularSize(l.path(0))
	if err != nil {
		return err
	}

	if size+int64(len(data)) > l.limit {
		if err := l.rotate(); err != nil {
			return err
		}
	}

	file, err := os.OpenFile(
		l.path(0),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY,
		0600,
	)

	if err != nil {
		return err
	}

	_, writeErr := file.Write(data)
	return errors.Join(writeErr, file.Close())
}

func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.closed {
		return nil
	}

	l.closed = true

	return l.lock.Close()
}
