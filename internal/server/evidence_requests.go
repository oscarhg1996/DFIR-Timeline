package server

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

const (
	maxEvidenceRequestSize = incident.MaxEvidenceBatchSize + 1024*1024
	evidenceReadTimeout    = 120 * time.Second
	evidenceWriteTimeout   = 180 * time.Second
)

func isTimelineMultipart(r *http.Request) bool {
	values := r.Header.Values("Content-Type")

	if len(values) != 1 {
		return false
	}

	mediaType, _, err := mime.ParseMediaType(values[0])

	return err == nil && mediaType == "multipart/form-data"
}

func setEvidenceDeadlines(w http.ResponseWriter) error {
	controller := http.NewResponseController(w)
	now := time.Now()

	err := controller.SetReadDeadline(
		now.Add(evidenceReadTimeout),
	)

	if err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}

	err = controller.SetWriteDeadline(
		now.Add(evidenceWriteTimeout),
	)

	if err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}

	return nil
}

func writeEvidenceRequestError(
	w http.ResponseWriter,
	err error,
) {
	var sizeError *http.MaxBytesError

	if errors.As(err, &sizeError) ||
		errors.Is(err, incident.ErrEvidenceTooLarge) ||
		errors.Is(err, incident.ErrEvidenceBatchTooLarge) {
		writeIncidentError(
			w,
			http.StatusRequestEntityTooLarge,
			"evidence_too_large",
			"Evidence exceeds the permitted upload size.",
		)
		return
	}

	if errors.Is(err, incident.ErrEvidenceWriteFailed) {
		writeIncidentError(
			w,
			http.StatusServiceUnavailable,
			"evidence_unavailable",
			"Unable to prepare evidence for storage.",
		)
		return
	}

	writeIncidentError(
		w,
		http.StatusBadRequest,
		"invalid_evidence_request",
		"Review the event metadata and selected files.",
	)
}

// evidencePartName reads the original disposition directly.
// Part.FileName is deliberately avoided because it may strip
// directory components before filename validation.
func evidencePartName(
	part *multipart.Part,
) (name string, filename string, hasFilename bool, err error) {
	values := part.Header.Values("Content-Disposition")

	if len(values) != 1 ||
		len(part.Header.Values("Content-Transfer-Encoding")) != 0 {
		return "", "", false, timeline.ErrInvalidAttachment
	}

	disposition, parameters, parseErr :=
		mime.ParseMediaType(values[0])

	if parseErr != nil || disposition != "form-data" {
		return "", "", false, timeline.ErrInvalidAttachment
	}

	for key := range parameters {
		if key != "name" && key != "filename" {
			return "", "", false, timeline.ErrInvalidAttachment
		}
	}

	filename, hasFilename = parameters["filename"]

	return parameters["name"], filename, hasFilename, nil
}

// decodeTimelineEvidenceRequest stages bounded file streams
// locally before passing them to the investigation store.
//
// The caller must invoke the returned cleanup function
// after completing the timeline operation.
func decodeTimelineEvidenceRequest(
	w http.ResponseWriter,
	r *http.Request,
	destination *timelineEventRequest,
	allowedFields []string,
) ([]incident.EvidenceUpload, func(), bool) {
	if r.ContentLength > int64(maxEvidenceRequestSize) {
		writeEvidenceRequestError(
			w, incident.ErrEvidenceBatchTooLarge,
		)
		return nil, nil, false
	}

	if err := setEvidenceDeadlines(w); err != nil {
		writeEvidenceRequestError(
			w, incident.ErrEvidenceWriteFailed,
		)
		return nil, nil, false
	}

	r.Body = http.MaxBytesReader(
		w, r.Body, int64(maxEvidenceRequestSize),
	)

	reader, err := r.MultipartReader()

	if err != nil {
		writeEvidenceRequestError(w, err)
		return nil, nil, false
	}

	// Metadata is required as the first multipart field.
	metadata, err := reader.NextRawPart()

	if err != nil {
		writeEvidenceRequestError(w, err)
		return nil, nil, false
	}

	name, _, hasFilename, err := evidencePartName(metadata)

	if err != nil || name != "event" || hasFilename {
		writeEvidenceRequestError(
			w, timeline.ErrInvalidAttachment,
		)
		return nil, nil, false
	}

	data, err := io.ReadAll(
		io.LimitReader(metadata, maxIncidentRequestSize+1),
	)

	if err != nil {
		writeEvidenceRequestError(w, err)
		return nil, nil, false
	}

	if len(data) > maxIncidentRequestSize {
		writeEvidenceRequestError(
			w, incident.ErrEvidenceBatchTooLarge,
		)
		return nil, nil, false
	}

	// Reuse the existing strict JSON decoder and field
	// allowlist instead of creating a weaker decoder.
	jsonRequest := r.Clone(r.Context())

	jsonRequest.Header = make(http.Header)
	jsonRequest.Header.Set("Content-Type", "application/json")
	jsonRequest.Body = io.NopCloser(bytes.NewReader(data))
	jsonRequest.ContentLength = int64(len(data))

	if !decodeIncidentRequest(
		w, jsonRequest, destination, allowedFields...,
	) {
		return nil, nil, false
	}

	// The staging directory contains only randomized names.
	// Original filenames are never used as temporary paths.
	var directory string
	var files []*os.File

	cleanup := func() {
		for _, file := range files {
			file.Close()
		}

		if directory != "" {
			os.RemoveAll(directory)
		}
	}

	success := false

	defer func() {
		if !success {
			cleanup()
		}
	}()

	uploads := make([]incident.EvidenceUpload, 0)
	remaining := int64(incident.MaxEvidenceBatchSize)

	for {
		if err := r.Context().Err(); err != nil {
			writeEvidenceRequestError(w, err)
			return nil, nil, false
		}

		part, err := reader.NextRawPart()

		if err == io.EOF {
			break
		}

		if err != nil {
			writeEvidenceRequestError(w, err)
			return nil, nil, false
		}

		name, filename, hasFilename, err :=
			evidencePartName(part)

		if err != nil ||
			name != "files" ||
			!hasFilename ||
			!timeline.ValidAttachmentName(filename) ||
			len(uploads) >= timeline.MaxAttachmentsPerEvent {
			writeEvidenceRequestError(
				w, timeline.ErrInvalidAttachment,
			)
			return nil, nil, false
		}

		if directory == "" {
			directory, err = os.MkdirTemp(
				"", "dfir-evidence-staging-",
			)

			if err != nil {
				writeEvidenceRequestError(
					w, incident.ErrEvidenceWriteFailed,
				)
				return nil, nil, false
			}
		}

		file, err := os.CreateTemp(directory, "upload-")

		if err != nil {
			writeEvidenceRequestError(
				w, incident.ErrEvidenceWriteFailed,
			)
			return nil, nil, false
		}

		files = append(files, file)

		limit := int64(timeline.MaxAttachmentSize)

		if remaining < limit {
			limit = remaining
		}

		size, err := io.Copy(
			file,
			io.LimitReader(part, limit+1),
		)

		if err != nil {
			writeEvidenceRequestError(w, err)
			return nil, nil, false
		}

		if size > limit {
			writeEvidenceRequestError(
				w, incident.ErrEvidenceTooLarge,
			)
			return nil, nil, false
		}

		remaining -= size

		if _, err := file.Seek(0, io.SeekStart); err != nil {
			writeEvidenceRequestError(
				w, incident.ErrEvidenceWriteFailed,
			)
			return nil, nil, false
		}

		uploads = append(uploads, incident.EvidenceUpload{
			OriginalName: filename,
			Reader:       file,
		})
	}

	// Consume any remaining request bytes so the outer
	// request-size limit also applies to the epilogue.
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		writeEvidenceRequestError(w, err)
		return nil, nil, false
	}

	success = true

	return uploads, cleanup, true
}
