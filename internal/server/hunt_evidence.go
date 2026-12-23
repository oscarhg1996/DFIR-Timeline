package server

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

type huntEvidenceRequest struct {
	Confirm bool `json:"confirm"`
}

func writeHuntEvidenceError(
	w http.ResponseWriter,
	err error,
) {
	var sizeError *http.MaxBytesError

	switch {
	case errors.Is(err, hunt.ErrEvidenceTooLarge),
		errors.As(err, &sizeError):

		writeHuntError(
			w, http.StatusRequestEntityTooLarge,
			"evidence_too_large",
			"Evidence exceeds the permitted file size.",
		)

	case errors.Is(err, hunt.ErrEvidenceQuota):
		writeHuntError(
			w, http.StatusRequestEntityTooLarge,
			"evidence_quota_exceeded",
			"This hunt has reached its evidence storage limit.",
		)

	case errors.Is(err, hunt.ErrInvalidEvidence):

		invalidHuntRequest(w)

	case errors.Is(err, hunt.ErrEvidenceNotFound):

		writeHuntError(
			w, http.StatusNotFound,
			"evidence_not_found",
			"Evidence association was not found.",
		)

	case errors.Is(err, hunt.ErrEvidenceIntegrity):

		writeHuntError(
			w, http.StatusConflict,
			"evidence_integrity_failed",
			"Stored evidence failed integrity verification.",
		)

	case errors.Is(err, incident.ErrEvidenceAccessExpired):

		writeHuntError(
			w, http.StatusUnauthorized,
			"session_expired",
			"Investigator authorization expired.",
		)

	default:
		writeHuntStoreError(w, err)
	}
}

func readHuntEvidenceUpload(
	w http.ResponseWriter,
	r *http.Request,
) (uint64, string, []byte, error) {
	const maximum = hunt.MaxEvidenceSize + 65536

	if r.ContentLength > maximum {
		return 0, "", nil, hunt.ErrEvidenceTooLarge
	}

	r.Body = http.MaxBytesReader(w, r.Body, maximum)

	reader, err := r.MultipartReader()

	if err != nil {
		return 0, "", nil, hunt.ErrInvalidEvidence
	}

	metadata, err := reader.NextRawPart()

	if err != nil {
		return 0, "", nil, err
	}

	name, _, hasFilename, err := evidencePartName(metadata)

	if err != nil || name != "revision" || hasFilename {
		return 0, "", nil, hunt.ErrInvalidEvidence
	}

	revisionData, err := io.ReadAll(
		io.LimitReader(metadata, 32),
	)

	if err != nil || len(revisionData) > 20 {
		return 0, "", nil, hunt.ErrInvalidEvidence
	}

	revision, err := strconv.ParseUint(
		string(revisionData), 10, 64,
	)

	if err != nil || revision == 0 {
		return 0, "", nil, hunt.ErrInvalidEvidence
	}

	part, err := reader.NextRawPart()

	if err != nil {
		return 0, "", nil, err
	}

	name, filename, hasFilename, err := evidencePartName(part)

	if err != nil ||
		name != "file" ||
		!hasFilename ||
		!timeline.ValidAttachmentName(filename) {

		return 0, "", nil, hunt.ErrInvalidEvidence
	}

	data, err := io.ReadAll(
		io.LimitReader(part, hunt.MaxEvidenceSize+1),
	)

	if err != nil {
		return 0, "", nil, err
	}

	if len(data) > hunt.MaxEvidenceSize {
		return 0, "", nil, hunt.ErrEvidenceTooLarge
	}

	_, err = reader.NextRawPart()

	if !errors.Is(err, io.EOF) {
		return 0, "", nil, hunt.ErrInvalidEvidence
	}

	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		return 0, "", nil, err
	}

	return revision, filename, data, nil
}

func registerHuntEvidenceRoutes(
	mux *http.ServeMux,
	manager *sessionManager,
	store *hunt.Store,
	protect func(bool, http.HandlerFunc) http.Handler,
) {
	gate := make(chan struct{}, 1)

	handler := protect(true, func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		select {
		case gate <- struct{}{}:
			defer func() { <-gate }()
		default:
			writeHuntError(
				w, http.StatusTooManyRequests,
				"evidence_busy",
				"Another evidence operation is in progress.",
			)
			return
		}

		token, validToken := extractBearerToken(r)

		if !validToken || !manager.verifySession(token) {
			writeHuntEvidenceError(
				w, incident.ErrEvidenceAccessExpired,
			)
			return
		}

		guard := func(commit func() error) error {
			return manager.commitEvidence(
				r.Context(), token, commit,
			)
		}

		identifier := r.PathValue("id")
		activityID := r.PathValue("activityId")
		attachmentID := r.PathValue("attachmentId")
		action := r.PathValue("action")

		if err := setEvidenceDeadlines(w); err != nil {
			writeHuntStoreError(w, err)
			return
		}

		if attachmentID == "" {
			revision, filename, data, err :=
				readHuntEvidenceUpload(w, r)

			if err != nil {
				writeHuntEvidenceError(w, err)
				return
			}

			if r.Context().Err() != nil ||
				!manager.verifySession(token) {

				writeHuntEvidenceError(
					w, incident.ErrEvidenceAccessExpired,
				)
				return
			}

			saved, err := store.AttachEvidence(
				identifier,
				revision,
				activityID,
				filename,
				data,
				guard,
			)

			if err != nil {
				writeHuntEvidenceError(w, err)
				return
			}

			writeHuntJSON(w, http.StatusCreated, saved)
			return
		}

		var input huntEvidenceRequest

		revision, ok := decodeHuntMutation(
			w, r, "evidence", &input,
		)

		if !ok {
			return
		}

		if !input.Confirm {
			invalidHuntRequest(w)
			return
		}

		switch action {
		case "remove":
			saved, err := store.RemoveEvidence(
				identifier, revision,
				activityID, attachmentID,
				guard,
			)

			if err != nil {
				writeHuntEvidenceError(w, err)
				return
			}

			writeHuntJSON(w, http.StatusOK, saved)

		case "verify", "download":
			attachment, data, err := store.ReadEvidence(
				identifier, revision,
				activityID, attachmentID,
			)

			if err != nil {
				writeHuntEvidenceError(w, err)
				return
			}

			if r.Context().Err() != nil ||
				!manager.verifySession(token) {

				writeHuntEvidenceError(
					w, incident.ErrEvidenceAccessExpired,
				)
				return
			}

			if action == "verify" {
				writeHuntJSON(w, http.StatusOK, map[string]any{
					"verified":      true,
					"attachment_id": attachment.ID,
					"sha256":        attachment.SHA256,
				})
				return
			}

			disposition := mime.FormatMediaType(
				"attachment",
				map[string]string{
					"filename": attachment.OriginalName,
				},
			)

			if disposition == "" {
				disposition = "attachment"
			}

			controller := http.NewResponseController(w)

			if err := controller.SetWriteDeadline(
				time.Now().Add(180 * time.Second),
			); err != nil &&
				!errors.Is(err, http.ErrNotSupported) {

				writeHuntStoreError(w, err)
				return
			}

			w.Header().Set(
				"Content-Type", "application/octet-stream",
			)

			w.Header().Set(
				"Content-Disposition", disposition,
			)

			w.Header().Set(
				"Content-Length", strconv.Itoa(len(data)),
			)

			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")

			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	mux.Handle(
		"POST /api/hunts/{id}/activities/{activityId}/evidence",
		handler,
	)

	mux.Handle(
		"POST /api/hunts/{id}/activities/{activityId}/evidence/{attachmentId}/{action}",
		handler,
	)
}
