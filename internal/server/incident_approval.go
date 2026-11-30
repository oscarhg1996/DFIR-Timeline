package server

import (
	"encoding/hex"
	"net/http"
	"strings"
)

// validateDuplicateApproval requires explicit confirmation
// and a correctly formatted conflict fingerprint.
func validateDuplicateApproval(
	w http.ResponseWriter,
	confirmed bool,
	fingerprint string,
) bool {
	if confirmed != (fingerprint != "") {
		writeIncidentError(
			w, http.StatusBadRequest,
			"invalid_approval",
			"Confirmation and conflict fingerprint must be supplied together",
		)
		return false
	}

	if !confirmed {
		return true
	}

	if len(fingerprint) != 64 ||
		fingerprint != strings.ToLower(fingerprint) {
		writeIncidentError(
			w, http.StatusBadRequest,
			"invalid_approval",
			"Invalid conflict fingerprint",
		)
		return false
	}

	if _, err := hex.DecodeString(fingerprint); err != nil {
		writeIncidentError(
			w, http.StatusBadRequest,
			"invalid_approval",
			"Invalid conflict fingerprint",
		)
		return false
	}

	return true
}
