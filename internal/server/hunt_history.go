package server

import (
	"errors"
	"net/http"
	"regexp"

	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
)

var huntSnapshotDigestPattern = regexp.MustCompile(
	`^[0-9a-f]{64}$`,
)

type huntRestoreInput struct {
	Confirm        bool   `json:"confirm"`
	TargetRevision uint64 `json:"target_revision"`
	SHA256         string `json:"sha256"`
}

func registerHuntHistoryRoutes(
	mux *http.ServeMux,
	store *hunt.Store,
	protect func(bool, http.HandlerFunc) http.Handler,
) {
	mux.Handle(
		"GET /api/hunts/{id}/history",
		protect(false, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			identifier := r.PathValue("id")

			record, err := store.Get(identifier)
			if err != nil {
				writeHuntStoreError(w, err)
				return
			}

			snapshots, err := store.ListRecovery(identifier)
			if err != nil {
				writeHuntStoreError(w, err)
				return
			}

			audit, err := store.ListAudit(identifier)
			if err != nil {
				writeHuntStoreError(w, err)
				return
			}

			latest, err := store.Get(identifier)
			if err != nil {
				writeHuntStoreError(w, err)
				return
			}

			if latest.Revision != record.Revision {
				writeHuntStoreError(
					w, hunt.ErrRevisionConflict,
				)
				return
			}

			warnings := make([]string, 0)

			validSnapshots := 0

			for _, snapshot := range snapshots {
				if !snapshot.Valid {
					warnings = append(
						warnings,
						"An invalid recovery snapshot has been retained.",
					)
					break
				}
			}

			for _, snapshot := range snapshots {
				if snapshot.Valid &&
					snapshot.Revision < record.Revision {
					validSnapshots++
				}
			}

			if validSnapshots > hunt.MaxRecoverySnapshots {
				warnings = append(
					warnings,
					"Recovery retention is incomplete. Additional snapshots have been preserved.",
				)
			}

			if len(audit) == 0 {
				warnings = append(
					warnings,
					"No audit entries are available. This hunt may predate audit logging.",
				)
			} else {
				if audit[len(audit)-1].Revision != record.Revision {
					warnings = append(
						warnings,
						"Audit history does not reach the current revision.",
					)
				}

				if audit[0].Revision != 1 {
					warnings = append(
						warnings,
						"Audit history begins after hunt creation.",
					)
				}

				for index := 1; index < len(audit); index++ {
					if audit[index].Revision !=
						audit[index-1].Revision+1 {
						warnings = append(
							warnings,
							"A gap or unexpected revision exists in the audit history.",
						)
						break
					}
				}
			}

			w.Header().Set("Cache-Control", "no-store")

			writeHuntJSON(w, http.StatusOK, map[string]any{
				"revision":  record.Revision,
				"snapshots": snapshots,
				"audit":     audit,
				"warnings":  warnings,
			})
		}),
	)

	mux.Handle(
		"POST /api/hunts/{id}/history/restore",
		protect(true, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			var input huntRestoreInput

			revision, ok := decodeHuntMutation(
				w, r, "restore", &input,
			)

			if !ok {
				return
			}

			if !input.Confirm ||
				input.TargetRevision == 0 ||
				input.TargetRevision >= revision ||
				!huntSnapshotDigestPattern.MatchString(input.SHA256) {

				invalidHuntRequest(w)
				return
			}

			record, err := store.RestoreRevision(
				r.PathValue("id"),
				revision,
				input.TargetRevision,
				input.SHA256,
			)

			switch {
			case errors.Is(err, hunt.ErrRecoveryNotFound):
				writeHuntError(
					w, http.StatusNotFound,
					"snapshot_not_found",
					"Recovery snapshot was not found.",
				)

			case errors.Is(err, hunt.ErrRecoveryConflict):
				writeHuntError(
					w, http.StatusConflict,
					"snapshot_conflict",
					"Recovery snapshot changed or failed verification.",
				)

			case err != nil:
				writeHuntStoreError(w, err)

			default:
				writeHuntJSON(w, http.StatusOK, record)
			}
		}),
	)
}
