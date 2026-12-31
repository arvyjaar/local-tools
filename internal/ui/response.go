package ui

import (
	"encoding/json"
	"net/http"

	"github.com/rs/zerolog"
)

// WriteHTML commits the requested status only after the entire view rendered successfully.
func WriteHTML(w http.ResponseWriter, req *http.Request, log zerolog.Logger, status int, html []byte, renderErr error) {
	if renderErr != nil {
		log.Error().Ctx(req.Context()).Err(renderErr).Msg("render failed")
		Fail(w, req, http.StatusInternalServerError, "Could not display this view.")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if _, err := w.Write(html); err != nil {
		log.Error().Ctx(req.Context()).Err(err).Msg("write response failed")
	}
}

// Fail sends a public message. A successful mutation can be followed by a failed listing or template.
// Preserve its outcome so the user knows which operation to retry.
func Fail(w http.ResponseWriter, req *http.Request, status int, message string) {
	var events struct{ Notify struct{ Message string } }
	if json.Unmarshal([]byte(w.Header().Get(hxTrigger)), &events) == nil && events.Notify.Message != "" {
		message = events.Notify.Message + " Could not refresh the view. Reload to see the current state."
	}
	w.Header().Del(hxTrigger)
	w.Header().Del(hxReplaceURL)
	if isHTMX(req) {
		Notify(w, LevelError, message)
	}
	http.Error(w, message, status)
}
