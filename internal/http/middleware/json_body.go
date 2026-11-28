package middleware

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

// ReadJSON reads one bounded JSON object and rejects unknown envelope fields.
// Requiring application/json also prevents a cross-site HTML form from
// posting a text/plain or URL-encoded payload to a JSON submission endpoint.
func ReadJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) bool {
	typ, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || typ != "application/json" {
		WriteError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Use application/json for this request.")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes))
	decoder.DisallowUnknownFields()
	err = decoder.Decode(dst)
	if err == nil {
		err = decoder.Decode(new(any))
		if err == io.EOF {
			return true
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		WriteError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Request body exceeds the allowed size.")
	} else {
		WriteError(w, http.StatusBadRequest, "bad_request", "Enter a valid JSON request.")
	}
	return false
}
