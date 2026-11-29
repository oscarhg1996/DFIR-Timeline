package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/oscarhg1996/DFIR-Timeline/internal/strictjson"
)

const maxIncidentRequestSize = 256 * 1024

func decodeIncidentRequest(
	w http.ResponseWriter,
	r *http.Request,
	destination any,
	allowedFields ...string,
) bool {
	contentTypes := r.Header.Values("Content-Type")

	if len(contentTypes) != 1 {
		writeIncidentError(
			w, http.StatusUnsupportedMediaType,
			"unsupported_media_type",
			"Expected application/json",
		)
		return false
	}

	mediaType, _, err := mime.ParseMediaType(contentTypes[0])

	if err != nil || mediaType != "application/json" {
		writeIncidentError(
			w, http.StatusUnsupportedMediaType,
			"unsupported_media_type",
			"Expected application/json",
		)
		return false
	}

	r.Body = http.MaxBytesReader(
		w, r.Body, maxIncidentRequestSize,
	)

	data, err := io.ReadAll(r.Body)

	if err != nil {
		var sizeError *http.MaxBytesError

		if errors.As(err, &sizeError) {
			writeIncidentError(
				w, http.StatusRequestEntityTooLarge,
				"request_too_large",
				"Incident request exceeds size limit",
			)
		} else {
			writeIncidentError(
				w, http.StatusBadRequest,
				"invalid_request",
				"Unable to read incident request",
			)
		}

		return false
	}

	if strictjson.Validate(data) != nil {
		writeIncidentError(
			w, http.StatusBadRequest,
			"invalid_json",
			"Invalid JSON request",
		)
		return false
	}

	var fields map[string]json.RawMessage

	if err := json.Unmarshal(data, &fields); err != nil ||
		fields == nil {
		writeIncidentError(
			w, http.StatusBadRequest,
			"invalid_request",
			"Expected a JSON object",
		)
		return false
	}

	allowed := make(map[string]bool, len(allowedFields))

	for _, field := range allowedFields {
		allowed[field] = true
	}

	for name, value := range fields {
		if !allowed[name] {
			writeIncidentError(
				w, http.StatusBadRequest,
				"invalid_request",
				"Unknown incident request field",
			)
			return false
		}

		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			writeIncidentError(
				w, http.StatusBadRequest,
				"invalid_request",
				"Null request fields are not permitted",
			)
			return false
		}
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		writeIncidentError(
			w, http.StatusBadRequest,
			"invalid_request",
			"Invalid incident request fields",
		)
		return false
	}

	return true
}
