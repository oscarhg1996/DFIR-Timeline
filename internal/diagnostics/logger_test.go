package diagnostics

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestStructuredRecord(t *testing.T) {
	logger, err := New(t.TempDir(), "0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	if err := logger.Record(ApplicationStarted); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(logger.path(0))
	if err != nil {
		t.Fatal(err)
	}

	var result map[string]string
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}

	if len(result) != 5 ||
		result["version"] != "0.9.0" ||
		result["event"] != "application_started" {
		t.Fatal("unexpected diagnostic record")
	}

	timestamp, err := time.Parse(
		time.RFC3339Nano,
		result["timestamp"],
	)

	if err != nil || timestamp.Location() != time.UTC {
		t.Fatal("invalid UTC timestamp")
	}
}

func TestRejectUnknownEvent(t *testing.T) {
	logger, err := New(t.TempDir(), "0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	if err := logger.Record(Event("sensitive test data")); err == nil {
		t.Fatal("unapproved diagnostic event accepted")
	}

	if _, err := os.Stat(logger.path(0)); !os.IsNotExist(err) {
		t.Fatal("rejected event created a log file")
	}
}

func TestRejectInvalidVersion(t *testing.T) {
	if logger, err := New(
		t.TempDir(),
		"unexpected data",
	); err == nil {
		logger.Close()
		t.Fatal("invalid version accepted")
	}
}

func TestRotationAndRetention(t *testing.T) {
	logger, err := newLogger(t.TempDir(), "0.9.0", 512)
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	for i := 0; i < 100; i++ {
		if err := logger.Record(ApplicationStarted); err != nil {
			t.Fatal(err)
		}
	}

	files, err := filepath.Glob(
		filepath.Join(logger.directory, "*.jsonl"),
	)

	if err != nil || len(files) != retainedFiles {
		t.Fatal("incorrect log retention")
	}

	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() > 512 {
			t.Fatal("log exceeded size limit")
		}
	}
}

func TestConcurrentRecords(t *testing.T) {
	logger, err := New(t.TempDir(), "0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	var wg sync.WaitGroup

	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := logger.Record(ApplicationStarted); err != nil {
				t.Error(err)
			}
		}()
	}

	wg.Wait()

	data, err := os.ReadFile(logger.path(0))
	if err != nil {
		t.Fatal(err)
	}

	count := 0
	for _, character := range data {
		if character == '\n' {
			count++
		}
	}

	if count != 50 {
		t.Fatal("diagnostic records lost")
	}
}

func TestSingleWriter(t *testing.T) {
	directory := t.TempDir()

	first, err := New(directory, "0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()

	if second, err := New(directory, "0.9.0"); err == nil {
		second.Close()
		t.Fatal("multiple diagnostic writers accepted")
	}

	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	third, err := New(directory, "0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	defer third.Close()
}

func TestClosedLogger(t *testing.T) {
	logger, err := New(t.TempDir(), "0.9.0")
	if err != nil {
		t.Fatal(err)
	}

	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}

	if err := logger.Record(ApplicationStopped); err == nil {
		t.Fatal("closed logger accepted a record")
	}
}

func TestRejectNonRegularLog(t *testing.T) {
	logger, err := New(t.TempDir(), "0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	if err := os.Mkdir(logger.path(0), 0700); err != nil {
		t.Fatal(err)
	}

	if err := logger.Record(ApplicationStarted); err == nil {
		t.Fatal("non-regular diagnostic file accepted")
	}
}
