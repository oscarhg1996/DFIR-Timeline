package hunt

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/oscarhg1996/DFIR-Timeline/internal/strictjson"
)

const IntelligenceSchemaVersion = 1
const MaxImportFileSize = 8 * 1024 * 1024

var (
	ErrInvalidImport = errors.New(
		"invalid threat intelligence import",
	)

	ErrUnsupportedImportSchema = errors.New(
		"unsupported intelligence schema",
	)

	ErrImportTooLarge = errors.New(
		"intelligence import exceeds supported size",
	)

	ErrExistingIntelligence = errors.New(
		"hunt already contains intelligence",
	)

	ErrEmptyIntelligence = errors.New(
		"import contains no intelligence",
	)
)

// IntelligenceImport is the external interchange format.
// It intentionally excludes investigation-specific fields.
type IntelligenceImport struct {
	SchemaVersion int          `json:"schema_version"`
	Intelligence  Intelligence `json:"intelligence"`
}

func (i Intelligence) IsEmpty() bool {
	return i.Summary == "" &&
		len(i.ThreatActors) == 0 &&
		len(i.Malware) == 0 &&
		len(i.Vulnerabilities) == 0 &&
		len(i.Sources) == 0 &&
		len(i.IOCs) == 0 &&
		len(i.IOAs) == 0 &&
		len(i.TTPs) == 0 &&
		len(i.Mitigations) == 0
}

func (i IntelligenceImport) Validate() error {
	if i.SchemaVersion != IntelligenceSchemaVersion {
		return ErrUnsupportedImportSchema
	}

	if i.Intelligence.IsEmpty() {
		return ErrEmptyIntelligence
	}

	return i.Intelligence.Validate()
}

// DecodeImport reads untrusted external intelligence.
// No network or filesystem operations are performed.
func DecodeImport(reader io.Reader) (IntelligenceImport, error) {
	data, err := io.ReadAll(
		io.LimitReader(reader, MaxImportFileSize+1),
	)

	if err != nil {
		return IntelligenceImport{}, err
	}

	if len(data) > MaxImportFileSize {
		return IntelligenceImport{}, ErrImportTooLarge
	}

	if err := strictjson.Validate(data); err != nil {
		return IntelligenceImport{}, ErrInvalidImport
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var record IntelligenceImport

	if err := decoder.Decode(&record); err != nil {
		return IntelligenceImport{}, ErrInvalidImport
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		return IntelligenceImport{}, ErrInvalidImport
	}

	if err := record.Validate(); err != nil {
		return IntelligenceImport{}, err
	}

	return record, nil
}

// ApplyImport merges intelligence into the selected hunt.
// It does not persist changes or alter hunting activities.
func ApplyImport(
	record Hunt,
	imported IntelligenceImport,
) (Hunt, error) {
	if err := record.Validate(); err != nil {
		return Hunt{}, err
	}

	if err := imported.Validate(); err != nil {
		return Hunt{}, err
	}

	merged, err := MergeIntelligence(
		record.Intelligence,
		imported.Intelligence,
	)

	if err != nil {
		return Hunt{}, err
	}

	record.Intelligence = merged

	if err := record.Validate(); err != nil {
		return Hunt{}, err
	}

	return record, nil
}

// ImportIntelligence saves intelligence using existing
// revision conflict protection.
func (s *Store) ImportIntelligence(
	id string,
	revision uint64,
	imported IntelligenceImport, guards ...EvidenceCommitGuard,
) (Hunt, error) {
	record, err := s.Get(id)

	if err != nil {
		return Hunt{}, err
	}

	if record.Revision != revision {
		return Hunt{}, ErrRevisionConflict
	}

	updated, err := ApplyImport(record, imported)

	if err != nil {
		return Hunt{}, err
	}

	return s.UpdateWithAction(updated, "intelligence_imported", guards...)
}
