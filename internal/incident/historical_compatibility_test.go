package incident

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

func TestHistoricalTimelineCompatibility(t *testing.T) {
	for _, version := range []string{"v03", "v04"} {
		t.Run(version, func(t *testing.T) {
			path := filepath.Join(
				"testdata", "historical",
				version+".json",
			)

			original, err := os.ReadFile(path)

			if err != nil {
				t.Fatal(err)
			}

			hash, err := os.ReadFile(path + ".sha256")

			if err != nil {
				t.Fatal(err)
			}

			document, err := timeline.Decode(
				bytes.NewReader(original),
			)

			if err != nil {
				t.Fatal(err)
			}

			if len(document.Events) != 2 ||
				len(document.Audit) != 2 ||
				document.Revision != 2 {
				t.Fatal("historical timeline state changed")
			}

			for _, event := range document.Events {
				if len(event.Attachments) != 0 ||
					len(event.References) != 0 {
					t.Fatal("unexpected historical evidence")
				}
			}

			encoded, err := timeline.Encode(document)

			if err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(original, encoded) {
				t.Fatal("historical canonical bytes changed")
			}

			currentVersion, err := timeline.Version(document)

			if err != nil {
				t.Fatal(err)
			}

			if currentVersion !=
				strings.TrimSpace(string(hash)) {
				t.Fatal("historical version token changed")
			}
		})
	}
}
