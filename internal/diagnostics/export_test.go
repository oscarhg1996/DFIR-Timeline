package diagnostics

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestExportValidRecords(t *testing.T) {
	logger, err := New(t.TempDir(), "0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	if err := logger.Record(ApplicationStarted); err != nil {
		t.Fatal(err)
	}

	data, err := logger.Export(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	archive, err := zip.NewReader(
		bytes.NewReader(data), int64(len(data)),
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(archive.File) != 1 ||
		archive.File[0].Name != "diagnostic-0.jsonl" {
		t.Fatal("unexpected archive contents")
	}

	file, err := archive.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	contents, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(
		contents, []byte("application_started"),
	) {
		t.Fatal("expected diagnostic record missing")
	}
}

func TestExportExcludesUnapprovedFiles(t *testing.T) {
	logger, err := New(t.TempDir(), "0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	if err := logger.Record(ApplicationStarted); err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(
		filepath.Join(logger.directory, "private.txt"),
		[]byte("synthetic sensitive information"),
		0600,
	)
	if err != nil {
		t.Fatal(err)
	}

	data, err := logger.Export(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	archive, err := zip.NewReader(
		bytes.NewReader(data), int64(len(data)),
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(archive.File) != 1 ||
		archive.File[0].Name != "diagnostic-0.jsonl" {
		t.Fatal("unapproved file included")
	}
}

func TestExportRejectsUnexpectedFields(t *testing.T) {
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

	data = bytes.Replace(
		data,
		[]byte("}\n"),
		[]byte(",\"private\":\"synthetic secret\"}\n"),
		1,
	)

	if err := os.WriteFile(
		logger.path(0), data, 0600,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := logger.Export(
		context.Background(),
	); err == nil {
		t.Fatal("unexpected diagnostic fields exported")
	}
}

func TestExportRejectsOversizedFile(t *testing.T) {
	logger, err := newLogger(t.TempDir(), "0.9.0", 512)
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	if err := os.WriteFile(
		logger.path(0), make([]byte, 513), 0600,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := logger.Export(
		context.Background(),
	); err == nil {
		t.Fatal("oversized diagnostic file exported")
	}
}

func TestExportRejectsCancelledContext(t *testing.T) {
	logger, err := New(t.TempDir(), "0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := logger.Export(ctx); err == nil {
		t.Fatal("cancelled export succeeded")
	}
}

func TestExportRejectsClosedLogger(t *testing.T) {
	logger, err := New(t.TempDir(), "0.9.0")
	if err != nil {
		t.Fatal(err)
	}

	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := logger.Export(
		context.Background(),
	); err == nil {
		t.Fatal("closed logger permitted export")
	}
}
