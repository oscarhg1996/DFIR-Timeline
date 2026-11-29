package profile

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
)

func TestPINRecordCreation(t *testing.T) {
	record, err := newPINRecord("0042")

	if err != nil {
		t.Fatal(err)
	}

	if err := validatePINRecord(record); err != nil {
		t.Fatal(err)
	}

	if !verifyPIN("0042", record) {
		t.Error("correct PIN rejected")
	}

	if verifyPIN("0043", record) {
		t.Error("incorrect PIN accepted")
	}

	if verifyPIN("42", record) {
		t.Error("malformed PIN accepted")
	}
}

func TestPINRecordsUseUniqueSalts(t *testing.T) {
	first, err := newPINRecord("1234")
	if err != nil {
		t.Fatal(err)
	}

	second, err := newPINRecord("1234")
	if err != nil {
		t.Fatal(err)
	}

	if bytes.Equal(first.Salt, second.Salt) {
		t.Error("PIN salts unexpectedly identical")
	}

	if bytes.Equal(first.PINHash, second.PINHash) {
		t.Error("derived PIN hashes unexpectedly identical")
	}
}

func TestRejectMalformedPINRecord(t *testing.T) {
	record, err := newPINRecord("1234")
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		modify func(*pinRecord)
	}{
		{
			"Unknown algorithm",
			func(r *pinRecord) {
				r.Algorithm = "unknown"
			},
		},
		{
			"Invalid iterations",
			func(r *pinRecord) {
				r.Iterations = 1
			},
		},
		{
			"Excessive iterations",
			func(r *pinRecord) {
				r.Iterations = 1000000000
			},
		},
		{
			"Missing salt",
			func(r *pinRecord) {
				r.Salt = nil
			},
		},
		{
			"Missing hash",
			func(r *pinRecord) {
				r.PINHash = nil
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			invalid := record
			tc.modify(&invalid)

			if verifyPIN("1234", invalid) {
				t.Error("malformed PIN record accepted")
			}
		})
	}
}

func TestPINRecordRejectsInvalidPIN(t *testing.T) {
	_, err := newPINRecord("123")

	if !errors.Is(err, ErrInvalidPIN) {
		t.Error("invalid PIN accepted")
	}
}

func TestPINRecordJSONStructure(t *testing.T) {
	record, err := newPINRecord("1234")
	if err != nil {
		t.Fatal(err)
	}

	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}

	var fields map[string]json.RawMessage

	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}

	expected := []string{
		"algorithm",
		"salt",
		"pin_hash",
		"iterations",
	}

	if len(fields) != len(expected) {
		t.Fatal("unexpected authentication fields")
	}

	for _, key := range expected {
		if _, exists := fields[key]; !exists {
			t.Error("expected authentication field missing")
		}
	}

	var restored pinRecord

	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}

	if !verifyPIN("1234", restored) {
		t.Error("serialized PIN record failed verification")
	}
}
