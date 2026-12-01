package incident

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

func evidenceTestRoot(t *testing.T) *os.Root {
	t.Helper()

	directory := t.TempDir()

	root, err := os.OpenRoot(directory)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		root.Close()
	})

	if err := root.Mkdir("evidence", 0700); err != nil {
		t.Fatal(err)
	}

	return root
}

func TestEvidenceCopyAndIntegrity(t *testing.T) {
	root := evidenceTestRoot(t)

	content := "Synthetic endpoint evidence"

	attachment, err := copyEvidence(
		root,
		"EndpointLogs.csv",
		strings.NewReader(content),
	)

	if err != nil {
		t.Fatal(err)
	}

	digest := sha256.Sum256([]byte(content))

	if attachment.SHA256 !=
		hex.EncodeToString(digest[:]) {
		t.Fatal("incorrect evidence hash")
	}

	if attachment.Size != int64(len(content)) {
		t.Fatal("incorrect evidence size")
	}

	if attachment.OriginalName != "EndpointLogs.csv" {
		t.Fatal("original filename changed")
	}

	relative, err := attachment.RelativePath()

	if err != nil {
		t.Fatal(err)
	}

	stored, err := root.ReadFile(
		filepath.FromSlash(relative),
	)

	if err != nil {
		t.Fatal(err)
	}

	if string(stored) != content {
		t.Fatal("stored evidence differs from input")
	}

	if err := verifyEvidence(root, attachment); err != nil {
		t.Fatal(err)
	}
}

func TestEvidenceFilenameCollisions(t *testing.T) {
	root := evidenceTestRoot(t)

	first, err := copyEvidence(
		root, "same.csv",
		strings.NewReader("first"),
	)

	if err != nil {
		t.Fatal(err)
	}

	second, err := copyEvidence(
		root, "same.csv",
		strings.NewReader("second"),
	)

	if err != nil {
		t.Fatal(err)
	}

	if first.ID == second.ID {
		t.Fatal("evidence identifier collision")
	}

	if first.SHA256 == second.SHA256 {
		t.Fatal("different contents share hash")
	}

	if err := verifyEvidence(root, first); err != nil {
		t.Fatal(err)
	}

	if err := verifyEvidence(root, second); err != nil {
		t.Fatal(err)
	}
}

func TestEvidenceRejectsUnsafeNames(t *testing.T) {
	root := evidenceTestRoot(t)

	for _, name := range []string{
		"../outside.txt",
		`..\outside.txt`,
		"/absolute.txt",
		`C:\outside.txt`,
		"file.txt:stream",
		"CON.txt",
		"NUL",
		"COM1.txt",
		"LPT1.txt",
		"file.txt.",
		"file.txt ",
		"",
	} {
		_, err := copyEvidence(
			root, name,
			strings.NewReader("test"),
		)

		if !errors.Is(
			err, timeline.ErrInvalidAttachment,
		) {
			t.Fatalf("unsafe filename accepted: %q", name)
		}
	}

	directory, err := root.Open("evidence")

	if err != nil {
		t.Fatal(err)
	}

	defer directory.Close()

	entries, err := directory.ReadDir(-1)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Fatal("invalid filenames created stored evidence")
	}
}

func TestEvidenceDetectsModifiedContent(t *testing.T) {
	root := evidenceTestRoot(t)

	attachment, err := copyEvidence(
		root, "sample.txt",
		strings.NewReader("original"),
	)

	if err != nil {
		t.Fatal(err)
	}

	relative, err := attachment.RelativePath()

	if err != nil {
		t.Fatal(err)
	}

	if err := root.WriteFile(
		filepath.FromSlash(relative),
		[]byte("modified"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	if err := verifyEvidence(root, attachment); err == nil {
		t.Fatal("modified evidence was accepted")
	}
}

func TestEvidenceDetectsMissingFile(t *testing.T) {
	root := evidenceTestRoot(t)

	attachment, err := copyEvidence(
		root, "sample.txt",
		strings.NewReader("synthetic"),
	)

	if err != nil {
		t.Fatal(err)
	}

	relative, err := attachment.RelativePath()

	if err != nil {
		t.Fatal(err)
	}

	if err := root.Remove(
		filepath.FromSlash(relative),
	); err != nil {
		t.Fatal(err)
	}

	if err := verifyEvidence(root, attachment); err == nil {
		t.Fatal("missing evidence was accepted")
	}
}

type failingEvidenceReader struct{}

func (failingEvidenceReader) Read(
	p []byte,
) (int, error) {
	return 0, errors.New("synthetic read failure")
}

func TestEvidenceFailedCopyCleanup(t *testing.T) {
	root := evidenceTestRoot(t)

	_, err := copyEvidence(
		root,
		"failed.csv",
		failingEvidenceReader{},
	)

	if !errors.Is(err, ErrEvidenceWriteFailed) {
		t.Fatal("expected evidence write failure")
	}

	directory, err := root.Open("evidence")

	if err != nil {
		t.Fatal(err)
	}

	defer directory.Close()

	entries, err := directory.ReadDir(-1)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Fatal("failed copy left incomplete evidence")
	}
}

func TestEvidenceRejectsSymlinkDirectory(t *testing.T) {
	directory := t.TempDir()
	outside := t.TempDir()

	err := os.Symlink(
		outside,
		filepath.Join(directory, "evidence"),
	)

	if err != nil {
		t.Skip("symlink creation unavailable")
	}

	root, err := os.OpenRoot(directory)

	if err != nil {
		t.Fatal(err)
	}

	defer root.Close()

	_, err = copyEvidence(
		root,
		"sample.txt",
		strings.NewReader("synthetic"),
	)

	if !errors.Is(err, ErrEvidenceDirectoryInvalid) {
		t.Fatal("symlink evidence directory accepted")
	}

	entries, err := os.ReadDir(outside)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Fatal("evidence escaped investigation boundary")
	}
}

func TestEvidenceVerifiedHandle(t *testing.T) {
	root := evidenceTestRoot(t)

	attachment, err := copyEvidence(
		root,
		"Evidence.txt",
		strings.NewReader("original"),
	)

	if err != nil {
		t.Fatal(err)
	}

	calls := 0

	err = withVerifiedEvidenceFile(
		root,
		attachment,
		func(file *os.File) error {
			calls++

			info, err := file.Stat()

			if err != nil {
				return err
			}

			relative, err := attachment.RelativePath()

			if err != nil {
				return err
			}

			stored, err := root.Lstat(
				filepath.FromSlash(relative),
			)

			if err != nil {
				return err
			}

			if !os.SameFile(info, stored) {
				t.Error("verified file identity differs")
			}

			if info.Size() != attachment.Size {
				t.Error("verified file size differs")
			}

			return nil
		},
	)

	if err != nil || calls != 1 {
		t.Fatalf(
			"verified callback failed: calls=%d err=%v",
			calls, err,
		)
	}

	relative, err := attachment.RelativePath()

	if err != nil {
		t.Fatal(err)
	}

	if err := root.WriteFile(
		filepath.FromSlash(relative),
		[]byte("modified"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	err = withVerifiedEvidenceFile(
		root,
		attachment,
		func(file *os.File) error {
			calls++
			return nil
		},
	)

	if err == nil {
		t.Fatal("modified evidence was accepted")
	}

	if calls != 1 {
		t.Fatal("compromised evidence reached callback")
	}
}
