package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
	"github.com/oscarhg1996/DFIR-Timeline/internal/strictjson"
)

type huntMetadataInput struct {
	Title      string      `json:"title"`
	CaseNumber string      `json:"case_number"`
	Objective  string      `json:"objective"`
	Scope      string      `json:"scope"`
	Status     hunt.Status `json:"status"`
}

const maxHuntMutationSize = hunt.MaxImportFileSize + 4096

func invalidHuntRequest(w http.ResponseWriter) {
	writeHuntError(
		w, http.StatusBadRequest,
		"invalid_hunt_request",
		"Invalid threat hunting request",
	)
}

// Every mutation contains a revision and one named payload.
// Unknown top-level and nested fields are rejected.
func decodeHuntMutation(
	w http.ResponseWriter,
	r *http.Request,
	payloadName string,
	destination any,
) (uint64, bool) {
	contentTypes := r.Header.Values("Content-Type")

	if len(contentTypes) != 1 {
		writeHuntError(
			w, http.StatusUnsupportedMediaType,
			"unsupported_media_type",
			"Expected application/json",
		)
		return 0, false
	}

	mediaType, _, err := mime.ParseMediaType(
		contentTypes[0],
	)

	if err != nil || mediaType != "application/json" {
		writeHuntError(
			w, http.StatusUnsupportedMediaType,
			"unsupported_media_type",
			"Expected application/json",
		)
		return 0, false
	}

	r.Body = http.MaxBytesReader(
		w, r.Body, maxHuntMutationSize,
	)

	data, err := io.ReadAll(r.Body)

	if err != nil {
		var sizeError *http.MaxBytesError

		if errors.As(err, &sizeError) {
			writeHuntError(
				w, http.StatusRequestEntityTooLarge,
				"request_too_large",
				"Hunt request exceeds size limit",
			)
		} else {
			invalidHuntRequest(w)
		}

		return 0, false
	}

	if strictjson.Validate(data) != nil {
		invalidHuntRequest(w)
		return 0, false
	}

	var fields map[string]json.RawMessage

	if err := json.Unmarshal(data, &fields); err != nil ||
		len(fields) != 2 {
		invalidHuntRequest(w)
		return 0, false
	}

	revisionData, hasRevision := fields["revision"]
	payload, hasPayload := fields[payloadName]

	if !hasRevision || !hasPayload {
		invalidHuntRequest(w)
		return 0, false
	}

	var revision uint64

	if err := json.Unmarshal(
		revisionData, &revision,
	); err != nil || revision == 0 {
		invalidHuntRequest(w)
		return 0, false
	}

	trimmed := bytes.TrimSpace(payload)

	if len(trimmed) == 0 || trimmed[0] != '{' {
		invalidHuntRequest(w)
		return 0, false
	}

	decoder := json.NewDecoder(
		bytes.NewReader(payload),
	)

	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		invalidHuntRequest(w)
		return 0, false
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		invalidHuntRequest(w)
		return 0, false
	}

	return revision, true
}

func loadHuntForMutation(
	w http.ResponseWriter,
	store *hunt.Store,
	id string,
	revision uint64,
) (hunt.Hunt, bool) {
	record, err := store.Get(id)

	if err != nil {
		writeHuntStoreError(w, err)
		return hunt.Hunt{}, false
	}

	if record.Revision != revision {
		writeHuntStoreError(
			w, hunt.ErrRevisionConflict,
		)
		return hunt.Hunt{}, false
	}

	return record, true
}

func persistHuntMutation(
	w http.ResponseWriter,
	store *hunt.Store,
	record hunt.Hunt,
) {
	if err := record.Validate(); err != nil {
		writeHuntError(
			w, http.StatusBadRequest,
			"invalid_hunt_data",
			"Hunt data failed validation",
		)
		return
	}

	updated, err := store.Update(record)

	if err != nil {
		writeHuntStoreError(w, err)
		return
	}

	writeHuntJSON(w, http.StatusOK, updated)
}

func registerHuntMutations(
	mux *http.ServeMux,
	store *hunt.Store,
	protect func(bool, http.HandlerFunc) http.Handler,
) {
	mux.Handle(
		"PUT /api/hunts/{id}/metadata",
		protect(true, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			var input huntMetadataInput

			revision, ok := decodeHuntMutation(
				w, r, "metadata", &input,
			)

			if !ok {
				return
			}

			record, ok := loadHuntForMutation(
				w, store, r.PathValue("id"), revision,
			)

			if !ok {
				return
			}

			record.Metadata.Title =
				strings.TrimSpace(input.Title)

			record.Metadata.CaseNumber =
				strings.TrimSpace(input.CaseNumber)

			record.Metadata.Objective = input.Objective
			record.Metadata.Scope = input.Scope
			record.Metadata.Status = input.Status

			persistHuntMutation(w, store, record)
		}),
	)

	mux.Handle(
		"POST /api/hunts/{id}/intelligence/import",
		protect(true, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			var payload json.RawMessage

			revision, ok := decodeHuntMutation(
				w, r, "import", &payload,
			)

			if !ok {
				return
			}

			imported, err := hunt.DecodeImport(
				bytes.NewReader(payload),
			)

			if errors.Is(err, hunt.ErrImportTooLarge) {
				writeHuntError(
					w, http.StatusRequestEntityTooLarge,
					"import_too_large",
					"Intelligence import exceeds size limit",
				)
				return
			}

			if err != nil {
				writeHuntError(
					w, http.StatusBadRequest,
					"invalid_intelligence",
					"Invalid threat intelligence import",
				)
				return
			}

			updated, err := store.ImportIntelligence(
				r.PathValue("id"), revision, imported,
			)

			if errors.Is(err, hunt.ErrExistingIntelligence) {
				writeHuntError(
					w, http.StatusConflict,
					"intelligence_exists",
					"Hunt already contains intelligence",
				)
				return
			}

			if err != nil {
				writeHuntStoreError(w, err)
				return
			}

			writeHuntJSON(w, http.StatusOK, updated)
		}),
	)

	mux.Handle(
		"PUT /api/hunts/{id}/intelligence",
		protect(true, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			var input hunt.Intelligence

			revision, ok := decodeHuntMutation(
				w, r, "intelligence", &input,
			)

			if !ok {
				return
			}

			record, ok := loadHuntForMutation(
				w, store, r.PathValue("id"), revision,
			)

			if !ok {
				return
			}

			record.Intelligence = input

			persistHuntMutation(w, store, record)
		}),
	)

	mux.Handle(
		"POST /api/hunts/{id}/activities",
		protect(true, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			var input hunt.ActivityInput

			revision, ok := decodeHuntMutation(
				w, r, "activity", &input,
			)

			if !ok {
				return
			}

			if _, err := hunt.NewActivity(input); err != nil {
				invalidHuntRequest(w)
				return
			}

			updated, err := store.AddActivity(
				r.PathValue("id"), revision, input,
			)

			if err != nil {
				writeHuntStoreError(w, err)
				return
			}

			writeHuntJSON(
				w, http.StatusCreated, updated,
			)
		}),
	)

	mux.Handle(
		"PUT /api/hunts/{id}/activities/{activityId}",
		protect(true, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			var input hunt.ActivityInput

			revision, ok := decodeHuntMutation(
				w, r, "activity", &input,
			)

			if !ok {
				return
			}

			if _, err := hunt.NewActivity(input); err != nil {
				invalidHuntRequest(w)
				return
			}

			updated, err := store.UpdateActivity(
				r.PathValue("id"),
				revision,
				r.PathValue("activityId"),
				input,
			)

			if err != nil {
				writeHuntStoreError(w, err)
				return
			}

			writeHuntJSON(w, http.StatusOK, updated)
		}),
	)

	mux.Handle(
		"PUT /api/hunts/{id}/assessment",
		protect(true, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			var input hunt.Assessment

			revision, ok := decodeHuntMutation(
				w, r, "assessment", &input,
			)

			if !ok {
				return
			}

			record, ok := loadHuntForMutation(
				w, store, r.PathValue("id"), revision,
			)

			if !ok {
				return
			}

			record.Assessment = input

			persistHuntMutation(w, store, record)
		}),
	)
}
