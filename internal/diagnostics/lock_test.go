package diagnostics

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestRecoverExistingLockFile(t *testing.T) {
	directory := t.TempDir()
	logs := filepath.Join(directory, "diagnostics")

	if err := os.MkdirAll(logs, 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		filepath.Join(logs, ".writer.lock"),
		nil,
		0600,
	); err != nil {
		t.Fatal(err)
	}

	logger, err := New(directory, "0.9.0")
	if err != nil {
		t.Fatal("abandoned lock prevented startup", err)
	}

	defer logger.Close()

	if err := logger.Record(ApplicationStarted); err != nil {
		t.Fatal(err)
	}
}

func TestWriterLockCrashHelper(t *testing.T) {
	directory := os.Getenv("DFIR_DIAGNOSTIC_LOCK_TEST")
	if directory == "" {
		return
	}

	logger, err := New(directory, "0.9.0")
	if err != nil {
		t.Fatal(err)
	}

	defer logger.Close()

	fmt.Println("LOCK_ACQUIRED")

	for {
		time.Sleep(time.Second)
	}
}

func TestRecoverAfterProcessTermination(t *testing.T) {
	directory := t.TempDir()

	cmd := exec.Command(
		os.Args[0],
		"-test.run=^TestWriterLockCrashHelper$",
	)

	cmd.Env = append(
		os.Environ(),
		"DFIR_DIAGNOSTIC_LOCK_TEST="+directory,
	)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	ready := make(chan bool, 1)

	go func() {
		scanner := bufio.NewScanner(stdout)

		for scanner.Scan() {
			if scanner.Text() == "LOCK_ACQUIRED" {
				ready <- true
				return
			}
		}

		ready <- false
	}()

	select {
	case acquired := <-ready:
		if !acquired {
			t.Fatal("child process failed to acquire lock")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("child lock acquisition timed out")
	}

	if logger, err := New(directory, "0.9.0"); err == nil {
		logger.Close()
		t.Fatal("second writer obtained active lock")
	}

	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}

	_ = cmd.Wait()

	logger, err := New(directory, "0.9.0")
	if err != nil {
		t.Fatal("process termination prevented recovery", err)
	}

	defer logger.Close()

	if err := logger.Record(ApplicationStarted); err != nil {
		t.Fatal(err)
	}
}
