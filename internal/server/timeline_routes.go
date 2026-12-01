package server

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

var timelineVersionPattern = regexp.MustCompile(
	`^[0-9a-f]{64}$`,
)

var timelineIDPattern = regexp.MustCompile(
	`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
)

type timelineEventRequest struct {
	AttackTechniqueIDs     []string             `json:"attack_technique_ids"`
	Tags                   []string             `json:"tags"`
	References             []timeline.Reference `json:"references"`
	RetainedAttachmentIDs  []string             `json:"retained_attachment_ids"`
	PresentationColor      *string              `json:"presentation_color"`
	ExpectedRevision       string               `json:"expected_revision"`
	ExpectedVersion        string               `json:"expected_version"`
	EventRevision          string               `json:"event_revision"`
	Date                   string               `json:"date"`
	Time                   string               `json:"time"`
	Timezone               string               `json:"timezone"`
	UTCOffset              string               `json:"utc_offset"`
	Title                  string               `json:"title"`
	Description            string               `json:"description"`
	EvidenceSource         string               `json:"evidence_source"`
	HiddenFromPresentation *bool                `json:"hidden_from_presentation"`
	ConfirmDelete          bool                 `json:"confirm_delete"`
}

type timelineResponse struct {
	SchemaVersion int              `json:"schema_version"`
	IncidentID    string           `json:"incident_id"`
	RevisionExact string           `json:"revision_exact"`
	VersionToken  string           `json:"version_token"`
	Events        []timeline.Event `json:"events"`
	AuditCount    int              `json:"audit_count"`
}

func newTimelineResponse(
	result incident.VersionedTimeline,
) timelineResponse {
	return timelineResponse{
		SchemaVersion: result.Document.SchemaVersion,
		IncidentID:    result.Document.IncidentID,
		RevisionExact: strconv.FormatUint(
			result.Document.Revision, 10,
		),
		VersionToken: result.VersionToken,
		Events:       result.Document.Events,
		AuditCount:   len(result.Document.Audit),
	}
}

func parseTimelineRevision(
	value string,
) (uint64, bool) {
	revision, err := strconv.ParseUint(value, 10, 64)

	return revision, err == nil &&
		strconv.FormatUint(revision, 10) == value
}

func writeTimelineError(
	w http.ResponseWriter,
	err error,
) {
	status := http.StatusServiceUnavailable
	code := "timeline_unavailable"
	message := "Timeline operation could not be completed."

	switch {
	case errors.Is(err, incident.ErrEvidenceAccessExpired):
		status = http.StatusUnauthorized
		code = "session_expired"
		message = "Investigator authorization expired."

	case errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):
		status = http.StatusRequestTimeout
		code = "request_cancelled"
		message = "The evidence operation was cancelled."

	case errors.Is(err, incident.ErrInvalidID):
		status = http.StatusBadRequest
		code = "invalid_incident_id"
		message = "Invalid investigation identifier."

	case errors.Is(err, incident.ErrIncidentNotFound):
		status = http.StatusNotFound
		code = "incident_not_found"
		message = "Investigation not found."

	case errors.Is(err, timeline.ErrEventNotFound):
		status = http.StatusNotFound
		code = "event_not_found"
		message = "Timeline event not found."

	case errors.Is(err, timeline.ErrAmbiguousTimestamp):
		status = http.StatusBadRequest
		code = "ambiguous_timestamp"
		message = "This local time occurs twice. Select the explicit standard or daylight timezone, such as EST or EDT, using the original evidence."

	case errors.Is(err, timeline.ErrNonexistentTimestamp):
		status = http.StatusBadRequest
		code = "nonexistent_timestamp"
		message = "This local timestamp does not exist in the selected timezone."

	case errors.Is(err, timeline.ErrInvalidOffset):
		status = http.StatusBadRequest
		code = "invalid_offset"
		message = "The UTC offset is invalid for the supplied timestamp."

	case errors.Is(err, timeline.ErrInvalidSourceTimestamp),
		errors.Is(err, timeline.ErrInvalidSourceTimezone),
		errors.Is(err, timeline.ErrInvalidEventText):
		status = http.StatusBadRequest
		code = "invalid_event"
		message = "Review the event fields and source timestamp."

	case errors.Is(err, timeline.ErrInvalidAttackTechnique):
		status = http.StatusBadRequest
		code = "invalid_attack_technique"
		message = "Review the assigned ATT&CK techniques."

	case errors.Is(err, timeline.ErrInvalidTag):
		status = http.StatusBadRequest
		code = "invalid_tag"
		message = "Review the assigned event tags."

	case errors.Is(err, timeline.ErrInvalidReference):
		status = http.StatusBadRequest
		code = "invalid_reference"
		message = "Review the evidence URLs and labels."

	case errors.Is(err, timeline.ErrInvalidAttachment):
		status = http.StatusBadRequest
		code = "invalid_attachment"
		message = "Review the selected evidence attachments."

	case errors.Is(err, incident.ErrEvidenceTooLarge),
		errors.Is(err, incident.ErrEvidenceBatchTooLarge):
		status = http.StatusRequestEntityTooLarge
		code = "evidence_too_large"
		message = "Evidence exceeds the permitted upload size."

	case errors.Is(err, incident.ErrEvidenceWriteFailed),
		errors.Is(err, incident.ErrEvidenceDirectoryInvalid):
		code = "evidence_unavailable"
		message = "Evidence storage could not be completed."

	case errors.Is(err, timeline.ErrConfirmationRequired):
		status = http.StatusBadRequest
		code = "confirmation_required"
		message = "Explicit event deletion confirmation is required."

	case errors.Is(err, timeline.ErrTimelineConflict),
		errors.Is(err, timeline.ErrEventConflict):
		status = http.StatusConflict
		code = "timeline_conflict"
		message = "The timeline changed. Review the latest stored events."

	case errors.Is(err, timeline.ErrInvalidEvent),
		errors.Is(err, timeline.ErrInvalidEventRevision):
		status = http.StatusConflict
		code = "event_state_conflict"
		message = "Event state or application clock requires review."

	case errors.Is(err, timeline.ErrTimelineLimit):
		status = http.StatusConflict
		code = "timeline_limit"
		message = "Timeline storage capacity has been reached."

	case errors.Is(err, incident.ErrIncidentIdentityConflict):
		status = http.StatusConflict
		code = "identity_conflict"
		message = "Investigation identifier is ambiguous."

	case errors.Is(err, incident.ErrTimelineRecoveryRequired),
		errors.Is(err, incident.ErrIncidentRecoveryRequired),
		errors.Is(err, timeline.ErrInvalidDocument):
		status = http.StatusConflict
		code = "timeline_recovery_required"
		message = "Stored records require recovery review."

	case errors.Is(err, incident.ErrTimelineWriteFailed):
		code = "timeline_write_failed"
		message = "Timeline save could not be confirmed. Do not retry automatically."
	}

	writeIncidentError(w, status, code, message)
}

func registerTimelineRoutes(
	mux *http.ServeMux,
	manager *sessionManager,
	store *incident.Store,
	profileStore *profile.Store,
	expectedOrigin string,
) {

	registerEvidenceAccessRoutes(
		mux, manager, store, expectedOrigin,
	)

	evidenceUploadGate := make(chan struct{}, 1)
	protect := func(handler http.HandlerFunc) http.Handler {
		return requirePassiveSession(manager, handler)
	}

	mux.Handle(
		"GET /api/incidents/{id}/timeline",
		protect(func(w http.ResponseWriter, r *http.Request) {
			if store == nil {
				writeTimelineError(
					w, incident.ErrStorageUnavailable,
				)
				return
			}

			result, err := store.LoadTimelineByID(
				r.PathValue("id"),
			)

			if err != nil {
				writeTimelineError(w, err)
				return
			}

			writeIncidentJSON(
				w, http.StatusOK,
				newTimelineResponse(result),
			)
		}),
	)

	mutate := protect(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		origins := r.Header.Values("Origin")

		if len(origins) != 1 ||
			origins[0] != expectedOrigin {
			writeIncidentError(
				w, http.StatusForbidden,
				"forbidden_origin",
				"Invalid request origin.",
			)
			return
		}

		if store == nil || profileStore == nil {
			writeTimelineError(
				w, incident.ErrStorageUnavailable,
			)
			return
		}

		identifier := r.PathValue("id")
		eventID := r.PathValue("eventID")

		if !timelineIDPattern.MatchString(identifier) ||
			(r.Method != http.MethodPost &&
				!timelineIDPattern.MatchString(eventID)) {
			writeIncidentError(
				w, http.StatusBadRequest,
				"invalid_identifier",
				"Invalid investigation or event identifier.",
			)
			return
		}

		allowed := []string{
			"expected_revision",
			"expected_version",
		}

		if r.Method != http.MethodPost {
			allowed = append(allowed, "event_revision")
		}

		if r.Method == http.MethodDelete {
			allowed = append(allowed, "confirm_delete")
		} else {
			allowed = append(
				allowed,
				"date", "time", "timezone",
				"utc_offset", "title", "description",
				"evidence_source",
				"references", "tags", "attack_technique_ids",
				"hidden_from_presentation",
				"presentation_color",
			)
		}

		var request timelineEventRequest
		var uploads []incident.EvidenceUpload

		multipartRequest := isTimelineMultipart(r)

		if multipartRequest {
			if r.Method == http.MethodDelete {
				writeIncidentError(
					w, http.StatusUnsupportedMediaType,
					"unsupported_media_type",
					"Event deletion requires application/json.",
				)
				return
			}

			select {
			case evidenceUploadGate <- struct{}{}:
				defer func() { <-evidenceUploadGate }()
			default:
				writeIncidentError(
					w, http.StatusTooManyRequests,
					"evidence_upload_busy",
					"Another evidence upload is in progress.",
				)
				return
			}

			if r.Method == http.MethodPut {
				allowed = append(
					allowed, "retained_attachment_ids",
				)
			}

			var cleanup func()
			var ok bool

			uploads, cleanup, ok =
				decodeTimelineEvidenceRequest(
					w, r, &request, allowed,
				)

			if !ok {
				return
			}

			defer cleanup()

			token, validToken := extractBearerToken(r)

			if !validToken || !manager.verifySession(token) {
				writeTimelineError(
					w, incident.ErrEvidenceAccessExpired,
				)
				return
			}

			if err := r.Context().Err(); err != nil {
				writeEvidenceRequestError(w, err)
				return
			}
		} else {
			if !decodeIncidentRequest(
				w, r, &request, allowed...,
			) {
				return
			}
		}

		revision, valid := parseTimelineRevision(
			request.ExpectedRevision,
		)

		if !valid ||
			!timelineVersionPattern.MatchString(
				request.ExpectedVersion,
			) {
			writeIncidentError(
				w, http.StatusBadRequest,
				"invalid_version",
				"A valid timeline revision and version are required.",
			)
			return
		}

		var eventRevision uint64

		if r.Method != http.MethodPost {
			eventRevision, valid = parseTimelineRevision(
				request.EventRevision,
			)

			if !valid || eventRevision == 0 {
				writeIncidentError(
					w, http.StatusBadRequest,
					"invalid_event_revision",
					"A valid event revision is required.",
				)
				return
			}
		}

		if r.Method == http.MethodPut &&
			request.HiddenFromPresentation == nil {
			writeIncidentError(
				w, http.StatusBadRequest,
				"invalid_event",
				"Event presentation visibility is required.",
			)
			return
		}

		investigator, err := profileStore.Load()

		if errors.Is(err, profile.ErrProfileNotFound) {
			writeIncidentError(
				w, http.StatusConflict,
				"profile_required",
				"Configure an investigator profile first.",
			)
			return
		}

		if err != nil {
			writeIncidentError(
				w, http.StatusServiceUnavailable,
				"profile_unavailable",
				"Unable to load investigator profile.",
			)
			return
		}

		if err := timeline.ValidateTags(request.Tags); err != nil {
			writeTimelineError(w, err)
			return
		}

		techniques, err := timeline.ResolveAttackTechniques(
			request.AttackTechniqueIDs,
		)

		if err != nil {
			writeTimelineError(w, err)
			return
		}

		input := timeline.EventInput{
			AttackTechniques:  techniques,
			Tags:              request.Tags,
			References:        request.References,
			PresentationColor: request.PresentationColor,
			Timestamp: timeline.TimestampInput{
				Date:      request.Date,
				Time:      request.Time,
				Timezone:  request.Timezone,
				UTCOffset: request.UTCOffset,
			},
			Title:          request.Title,
			Description:    request.Description,
			EvidenceSource: request.EvidenceSource,
		}

		if request.HiddenFromPresentation != nil {
			input.HiddenFromPresentation =
				*request.HiddenFromPresentation
		}

		token, validToken := extractBearerToken(r)

		commitGuard := func(commit func() error) error {
			if !validToken {
				return incident.ErrEvidenceAccessExpired
			}

			return manager.commitEvidence(
				r.Context(), token, commit,
			)
		}

		var result incident.VersionedTimeline

		status := http.StatusOK

		switch r.Method {
		case http.MethodPost:
			if multipartRequest {
				result, err = store.AddEventWithEvidenceByID(
					identifier, revision,
					request.ExpectedVersion,
					input, uploads, investigator,
					commitGuard,
				)
			} else {
				result, err = store.AddEventByID(
					identifier, revision,
					request.ExpectedVersion,
					input, investigator,
				)
			}

			status = http.StatusCreated

		case http.MethodPut:
			if multipartRequest {
				result, err = store.EditEventWithEvidenceByID(
					identifier, revision,
					request.ExpectedVersion,
					eventID, eventRevision,
					input, request.RetainedAttachmentIDs,
					uploads, investigator,
					commitGuard,
				)
			} else {
				result, err = store.EditEventByID(
					identifier, revision,
					request.ExpectedVersion,
					eventID, eventRevision,
					input, investigator,
				)
			}

		case http.MethodDelete:
			result, err = store.DeleteEventByID(
				identifier, revision,
				request.ExpectedVersion,
				eventID, eventRevision,
				request.ConfirmDelete,
				investigator,
			)

		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		if err != nil {
			writeTimelineError(w, err)
			return
		}

		writeIncidentJSON(
			w, status, newTimelineResponse(result),
		)
	})

	mux.Handle(
		"POST /api/incidents/{id}/events", mutate,
	)

	mux.Handle(
		"PUT /api/incidents/{id}/events/{eventID}", mutate,
	)

	mux.Handle(
		"DELETE /api/incidents/{id}/events/{eventID}", mutate,
	)
}
