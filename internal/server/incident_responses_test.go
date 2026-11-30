package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
)

func TestIncidentRevisionPrecisionRetrieval(t *testing.T) {
	f := newIncidentAPIFixture(t)

	record := f.record

	// One greater than 2^53.
	record.Revision = 9007199254740993

	data, err := incident.Encode(record)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		f.directory, f.name, "incident.json",
	)

	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	response := f.request(
		http.MethodGet,
		"/api/incidents/"+record.ID,
		f.token,
		incidentTestHost,
		"",
	)

	requireUpdateStatus(t, response, http.StatusOK)

	var result incidentRecordResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.RevisionExact != "9007199254740993" ||
		result.Record.Revision != record.Revision {
		t.Fatal("revision precision lost")
	}

	expectedVersion, err := incident.RecordVersion(record)
	if err != nil {
		t.Fatal(err)
	}

	if result.VersionToken != expectedVersion {
		t.Fatal("response normalization changed version token")
	}
}

func TestIncidentRevisionPrecisionCatalog(t *testing.T) {
	f := newIncidentAPIFixture(t)

	record := f.record
	record.Revision = ^uint64(0)

	data, err := incident.Encode(record)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		f.directory, f.name, "incident.json",
	)

	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	response := f.request(
		http.MethodGet,
		"/api/incidents",
		f.token,
		incidentTestHost,
		"",
	)

	requireUpdateStatus(t, response, http.StatusOK)

	var result incidentCatalogResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if len(result.Incidents) != 1 ||
		result.Incidents[0].RevisionExact !=
			"18446744073709551615" {
		t.Fatal("catalog revision precision lost")
	}
}

func TestIncidentRevisionPrecisionCreation(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	response := f.validRequest(
		`{"title":"Revision Response Test"}`,
	)

	requireUpdateStatus(t, response, http.StatusCreated)

	var result incidentRecordResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.RevisionExact != "1" ||
		result.Record.Revision != 1 {
		t.Fatal("incorrect creation revision")
	}

	saved, err := f.store.LoadByID(result.Record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.VersionToken != result.VersionToken {
		t.Fatal("response differs from persisted version")
	}
}

func TestIncidentRevisionPrecisionUnavailable(t *testing.T) {
	f := newIncidentAPIFixture(t)

	path := filepath.Join(
		f.directory, f.name, "incident.json",
	)

	if err := os.WriteFile(
		path, []byte("{invalid"), 0600,
	); err != nil {
		t.Fatal(err)
	}

	response := f.request(
		http.MethodGet,
		"/api/incidents",
		f.token,
		incidentTestHost,
		"",
	)

	requireUpdateStatus(t, response, http.StatusOK)

	var result struct {
		Incidents []map[string]json.RawMessage `json:"incidents"`
	}

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if len(result.Incidents) != 1 {
		t.Fatal("incorrect catalog size")
	}

	entry := result.Incidents[0]

	if string(entry["state"]) != `"recovery_required"` {
		t.Fatal("incorrect recovery classification")
	}

	if _, exists := entry["revision_exact"]; exists {
		t.Fatal("unavailable record exposed misleading revision")
	}
}

func TestIncidentRevisionPrecisionUpdate(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	record := f.record
	record.Revision = 9007199254740992

	data, err := incident.Encode(record)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		f.directory, f.name, "incident.json",
	)

	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	fields := updateRequestFields(t, record)
	fields["description"] = "Large revision modification"

	response := submitUpdateRequest(t, f, fields)

	requireUpdateStatus(t, response, http.StatusOK)

	var result incidentUpdateResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.RevisionExact != "9007199254740993" ||
		result.Record.Revision != record.Revision+1 {
		t.Fatal("updated revision precision lost")
	}

	saved, err := f.store.LoadByID(record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.VersionToken != result.VersionToken {
		t.Fatal("persisted version differs from response")
	}
}
