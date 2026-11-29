package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
)

const maxExchangeBodySize = 1024

var errInvalidExchangeBody = errors.New("invalid exchange body")

type launchExchangeResponse struct {
	SessionToken string `json:"session_token"`
}

// decodeLaunchToken accepts exactly one JSON object
// containing exactly one launch_token string.
func decodeLaunchToken(reader io.Reader) (string, error) {
	decoder := json.NewDecoder(reader)

	start, err := decoder.Token()
	if err != nil {
		return "", err
	}

	if start != json.Delim('{') {
		return "", errInvalidExchangeBody
	}

	key, err := decoder.Token()
	if err != nil {
		return "", err
	}

	if key != "launch_token" {
		return "", errInvalidExchangeBody
	}

	value, err := decoder.Token()
	if err != nil {
		return "", err
	}

	token, ok := value.(string)
	if !ok {
		return "", errInvalidExchangeBody
	}

	end, err := decoder.Token()
	if err != nil {
		return "", err
	}

	if end != json.Delim('}') {
		return "", errInvalidExchangeBody
	}

	_, err = decoder.Token()

	if err == io.EOF {
		return token, nil
	}

	if err != nil {
		return "", err
	}

	return "", errInvalidExchangeBody
}

// launchExchangeHandler exchanges a single-use launch
// credential for an authorized session credential.
func launchExchangeHandler(
	manager *sessionManager,
	expectedOrigin string,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origins := r.Header.Values("Origin")

		if len(origins) != 1 || origins[0] != expectedOrigin {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}

		contentTypes := r.Header.Values("Content-Type")

		if len(contentTypes) != 1 {
			http.Error(w, "Unsupported Media Type",
				http.StatusUnsupportedMediaType)
			return
		}

		mediaType, _, err := mime.ParseMediaType(contentTypes[0])

		if err != nil || mediaType != "application/json" {
			http.Error(w, "Unsupported Media Type",
				http.StatusUnsupportedMediaType)
			return
		}

		r.Body = http.MaxBytesReader(
			w, r.Body, maxExchangeBodySize,
		)

		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeExchangeDecodeError(w, err)
			return
		}

		launchToken, err := decodeLaunchToken(
			bytes.NewReader(body),
		)

		if err != nil {
			writeExchangeDecodeError(w, err)
			return
		}

		sessionToken, err := manager.exchangeLaunchToken(
			launchToken,
		)

		if errors.Is(err, errInvalidLaunchToken) {
			http.Error(w, "Unauthorized",
				http.StatusUnauthorized)
			return
		}

		if err != nil {
			http.Error(w, "Internal Server Error",
				http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")

		err = json.NewEncoder(w).Encode(
			launchExchangeResponse{
				SessionToken: sessionToken,
			},
		)

		if err != nil {
			manager.revokeSession()
			log.Print("session exchange response write failed")
		}
	}
}

// writeExchangeDecodeError returns generic request errors.
func writeExchangeDecodeError(
	w http.ResponseWriter,
	err error,
) {
	var sizeError *http.MaxBytesError

	if errors.As(err, &sizeError) {
		http.Error(w, "Request Entity Too Large",
			http.StatusRequestEntityTooLarge)
		return
	}

	http.Error(w, "Bad Request", http.StatusBadRequest)
}

// sessionStatusHandler confirms an authorized session.
func sessionStatusHandler(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if _, err := w.Write([]byte(`{"authenticated":true}`)); err != nil {
		log.Print("session status response write failed")
	}
}
