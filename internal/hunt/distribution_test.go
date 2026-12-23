package hunt

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDistributedIntelligenceExample(t *testing.T) {
	path := filepath.Join(
		"..", "..",
		"skills",
		"threat-intelligence",
		"example.json",
	)

	file, err := os.Open(path)

	if err != nil {
		t.Fatal(err)
	}

	defer file.Close()

	imported, err := DecodeImport(file)

	if err != nil {
		t.Fatal(err)
	}

	record := testHunt(t)

	updated, err := ApplyImport(record, imported)

	if err != nil {
		t.Fatal(err)
	}

	intelligence := updated.Intelligence

	if len(intelligence.IOCs) != 7 ||
		len(intelligence.IOAs) != 2 ||
		len(intelligence.TTPs) != 2 ||
		len(intelligence.Mitigations) != 2 ||
		len(intelligence.Sources) != 2 {

		t.Fatal("unexpected distributed intelligence contents")
	}

	if err := updated.Validate(); err != nil {
		t.Fatal(err)
	}

	repeated, err := ApplyImport(updated, imported)

	if err != nil {
		t.Fatal(err)
	}

	if len(repeated.Intelligence.IOCs) != 7 ||
		len(repeated.Intelligence.Sources) != 2 {

		t.Fatal("repeated distributed import created duplicates")
	}
}

func TestDistributedSkillFiles(t *testing.T) {
	root := filepath.Join(
		"..", "..",
		"skills",
		"threat-intelligence",
	)

	for _, name := range []string{
		"SKILL.md",
		"threat-intelligence.schema.json",
		"example.json",
		"README.md",
	} {
		info, err := os.Stat(
			filepath.Join(root, name),
		)

		if err != nil {
			t.Fatal(err)
		}

		if !info.Mode().IsRegular() ||
			info.Size() == 0 {

			t.Fatalf("invalid distribution file: %s", name)
		}
	}
}
