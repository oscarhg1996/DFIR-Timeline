package diagnostics

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

func validRecord(r record) bool {
	timestamp, err := time.Parse(
		time.RFC3339Nano, r.Timestamp,
	)

	if err != nil ||
		timestamp.UTC().Format(time.RFC3339Nano) != r.Timestamp {
		return false
	}

	if !versionPattern.MatchString(r.Version) ||
		!validEvent(r.Event) {
		return false
	}

	switch r.OS {
	case "windows", "darwin", "linux":
	default:
		return false
	}

	switch r.Architecture {
	case "amd64", "arm64", "386", "arm":
	default:
		return false
	}

	return true
}

// Export creates an archive containing only validated,
// canonical diagnostic records from approved files.
func (l *Logger) Export(ctx context.Context) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.closed {
		return nil, errors.New("diagnostic logger closed")
	}

	var output bytes.Buffer
	archive := zip.NewWriter(&output)

	defer archive.Close()

	for i := retainedFiles - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		path := l.path(i)

		info, err := os.Lstat(path)

		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil ||
			!info.Mode().IsRegular() ||
			info.Size() > l.limit {
			return nil, errors.New("invalid diagnostic file")
		}

		data, err := readValidatedFile(
			ctx, path, l.limit, info,
		)

		if err != nil {
			return nil, err
		}

		entry, err := archive.Create(
			fmt.Sprintf("diagnostic-%d.jsonl", i),
		)

		if err != nil {
			return nil, err
		}

		if _, err := entry.Write(data); err != nil {
			return nil, err
		}
	}

	if err := archive.Close(); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return output.Bytes(), nil
}

func readValidatedFile(
	ctx context.Context,
	path string,
	limit int64,
	original os.FileInfo,
) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("diagnostic file unavailable")
	}

	defer file.Close()

	opened, err := file.Stat()

	if err != nil ||
		!opened.Mode().IsRegular() ||
		!os.SameFile(original, opened) ||
		opened.Size() > limit {
		return nil, errors.New("diagnostic file changed")
	}

	data, err := io.ReadAll(
		io.LimitReader(file, limit+1),
	)

	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("diagnostic file exceeds limit")
	}

	var clean bytes.Buffer

	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 1024), 4096)

	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		line := scanner.Bytes()

		var r record

		if err := json.Unmarshal(line, &r); err != nil ||
			!validRecord(r) {
			return nil, errors.New("invalid diagnostic record")
		}

		canonical, err := json.Marshal(r)

		// Reject unknown fields, duplicate keys and any
		// data that differs from our own record format.
		if err != nil || !bytes.Equal(line, canonical) {
			return nil, errors.New("unexpected diagnostic data")
		}

		clean.Write(canonical)
		clean.WriteByte('\n')
	}

	if err := scanner.Err(); err != nil {
		return nil, errors.New("invalid diagnostic content")
	}

	return clean.Bytes(), nil
}
