package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

func decodeJSONBody(w http.ResponseWriter, r *http.Request, maxBytes int64, target any, invalidCode, trailingCode string) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request_body_too_large")
		} else {
			writeError(w, http.StatusBadRequest, invalidCode)
		}
		return false
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request_body_too_large")
		} else {
			writeError(w, http.StatusBadRequest, trailingCode)
		}
		return false
	}
	return true
}
