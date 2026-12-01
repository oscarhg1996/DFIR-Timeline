package incident

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/oscarhg1996/DFIR-Timeline/internal/strictjson"
)

const MaxIncidentFileSize = 256 * 1024

var (
	ErrInvalidIncidentJSON = errors.New(
		"invalid incident JSON",
	)

	ErrIncidentTooLarge = errors.New(
		"incident record exceeds supported size",
	)
)

// Encode validates and serializes an incident record.
func Encode(record Incident) ([]byte, error) {
	if err := record.Validate(); err != nil {
		return nil, err
	}

	data, err := json.MarshalIndent(
		record,
		"",
		"    ",
	)

	if err != nil {
		return nil, err
	}

	data = append(data, '\n')

	if len(data) > MaxIncidentFileSize {
		return nil, ErrIncidentTooLarge
	}

	return data, nil
}

// Decode reads and validates a bounded incident record.
func Decode(reader io.Reader) (Incident, error) {
	data, err := io.ReadAll(
		io.LimitReader(
			reader,
			MaxIncidentFileSize+1,
		),
	)

	if err != nil {
		return Incident{}, err
	}

	if len(data) > MaxIncidentFileSize {
		return Incident{}, ErrIncidentTooLarge
	}

	if err := strictjson.Validate(data); err != nil {
		return Incident{}, ErrInvalidIncidentJSON
	}

	decoder := json.NewDecoder(
		bytes.NewReader(data),
	)

	decoder.DisallowUnknownFields()

	var record Incident

	if err := decoder.Decode(&record); err != nil {
		return Incident{}, ErrInvalidIncidentJSON
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		return Incident{}, ErrInvalidIncidentJSON
	}

	if err := record.Validate(); err != nil {
		return Incident{}, err
	}

	return record, nil
}
