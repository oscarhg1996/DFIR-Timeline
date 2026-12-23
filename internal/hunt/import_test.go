package hunt

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func testImport(t *testing.T) IntelligenceImport {
	t.Helper()

	file, err := os.Open(
		"testdata/threat-intelligence.json",
	)

	if err != nil {
		t.Fatal(err)
	}

	defer file.Close()

	imported, err := DecodeImport(file)

	if err != nil {
		t.Fatal(err)
	}

	return imported
}

func TestDecodeIntelligenceImport(t *testing.T) {
	imported := testImport(t)

	if len(imported.Intelligence.IOCs) != 2 ||
		len(imported.Intelligence.IOAs) != 1 ||
		len(imported.Intelligence.TTPs) != 1 ||
		len(imported.Intelligence.Sources) != 1 ||
		len(imported.Intelligence.Mitigations) != 1 {
		t.Fatal("unexpected intelligence contents")
	}
}

func TestApplyImportPreservesHunt(t *testing.T) {
	record := testHunt(t)

	id, err := generateID()

	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()

	record.Activities = []Activity{
		{
			ID:          id,
			Title:       "Existing network review",
			Category:    "Network",
			Query:       "Existing analyst query",
			Status:      ActivityCompleted,
			Disposition: DispositionNoMatches,
			Findings:    "Existing findings",
			CreatedAt:   now,
			UpdatedAt:   now,
		},
	}

	record.Assessment.Conclusion = "Existing assessment"

	updated, err := ApplyImport(
		record, testImport(t),
	)

	if err != nil {
		t.Fatal(err)
	}

	if updated.ID != record.ID ||
		updated.Revision != record.Revision ||
		updated.Metadata != record.Metadata ||
		updated.Assessment != record.Assessment {
		t.Fatal("import changed protected hunt fields")
	}

	if len(updated.Activities) != 1 ||
		updated.Activities[0].Query != "Existing analyst query" ||
		updated.Activities[0].Findings != "Existing findings" {
		t.Fatal("import changed existing hunting activities")
	}

	if len(updated.Intelligence.IOCs) != 2 {
		t.Fatal("indicators were not imported")
	}

	if !record.Intelligence.IsEmpty() {
		t.Fatal("original hunt unexpectedly modified")
	}
}

func TestImportPreservesExistingIntelligence(t *testing.T) {
	record := testHunt(t)

	record.Intelligence.Summary = "Existing intelligence"

	updated, err := ApplyImport(record, testImport(t))

	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(
		updated.Intelligence.Summary,
		"Existing intelligence",
	) {
		t.Fatal("existing intelligence was lost")
	}

	if len(updated.Intelligence.IOCs) != 2 {
		t.Fatal("additional intelligence was not imported")
	}

	if record.Intelligence.Summary != "Existing intelligence" {
		t.Fatal("original record was modified")
	}
}

func TestImportUnsupportedSchema(t *testing.T) {
	imported := testImport(t)
	imported.SchemaVersion = 99

	if !errors.Is(
		imported.Validate(),
		ErrUnsupportedImportSchema,
	) {
		t.Fatal("unsupported import schema accepted")
	}
}

func TestImportEmptyIntelligenceRejected(t *testing.T) {
	imported := IntelligenceImport{
		SchemaVersion: IntelligenceSchemaVersion,
	}

	if !errors.Is(
		imported.Validate(),
		ErrEmptyIntelligence,
	) {
		t.Fatal("empty intelligence accepted")
	}
}

func TestImportProtectedFieldsRejected(t *testing.T) {
	data := `{
        "schema_version": 1,
        "intelligence": {"summary":"Example"},
        "activities": [],
        "assessment": {"conclusion":"Compromised"}
    }`

	_, err := DecodeImport(strings.NewReader(data))

	if !errors.Is(err, ErrInvalidImport) {
		t.Fatal("protected investigation fields accepted")
	}
}

func TestImportDuplicatePropertiesRejected(t *testing.T) {
	data := `{
        "schema_version":1,
        "schema_version":2,
        "intelligence":{"summary":"Example"}
    }`

	_, err := DecodeImport(strings.NewReader(data))

	if !errors.Is(err, ErrInvalidImport) {
		t.Fatal("duplicate import properties accepted")
	}
}

func TestImportTrailingContentRejected(t *testing.T) {
	data := `{
        "schema_version":1,
        "intelligence":{"summary":"Example"}
    } {}`

	_, err := DecodeImport(strings.NewReader(data))

	if !errors.Is(err, ErrInvalidImport) {
		t.Fatal("trailing JSON accepted")
	}
}

func TestImportSizeLimit(t *testing.T) {
	data := strings.Repeat(" ", MaxImportFileSize+1)

	_, err := DecodeImport(strings.NewReader(data))

	if !errors.Is(err, ErrImportTooLarge) {
		t.Fatal("oversized import accepted")
	}
}

func TestStoreImportIntelligence(t *testing.T) {
	store := testStore(t)
	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	updated, err := store.ImportIntelligence(
		record.ID,
		record.Revision,
		testImport(t),
	)

	if err != nil {
		t.Fatal(err)
	}

	if updated.Revision != 2 {
		t.Fatal("revision was not incremented")
	}

	saved, err := store.Get(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	if len(saved.Intelligence.IOCs) != 2 {
		t.Fatal("imported intelligence was not persisted")
	}
}

func TestStoreImportStaleRevision(t *testing.T) {
	store := testStore(t)
	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Update(record); err != nil {
		t.Fatal(err)
	}

	_, err := store.ImportIntelligence(
		record.ID,
		record.Revision,
		testImport(t),
	)

	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatal("stale import revision accepted")
	}
}
