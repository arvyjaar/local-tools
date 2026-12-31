package ui

import (
	"encoding/json"
	"net/http"
)

// htmx headers used by the server, see https://htmx.org/reference/#headers.
const (
	hxRequest        = "HX-Request"                 // request: sent by htmx
	hxHistoryRestore = "HX-History-Restore-Request" // request: htmx lost its history cache and needs the full page
	hxTrigger        = "HX-Trigger"                 // response: events for the page, as JSON {"event": detail}
	hxReplaceURL     = "HX-Replace-Url"             // response: URL for the address bar, without a new history entry
)

// Events sent to the page in HX-Trigger, handled in ui.js.
const (
	eventNotify          = "notify"           // {level, message}: show a toast
	eventConfirmRequired = "confirm-required" // {name, message}: ask again for the delete, with the name typed
)

// Toast levels. Success toasts close by themselves; error toasts stay until dismissed.
const (
	LevelSuccess = "success"
	LevelError   = "error"
)

func isHTMX(r *http.Request) bool {
	return r.Header.Get(hxRequest) == "true"
}

// Partial reports whether to answer with a page fragment rather than the full page: htmx asks, and
// it is not restoring history, which needs the whole page. With historyRestoreAsHxRequest off (see
// layout.html) such requests carry no HX-Request anyway; the second check covers older pages.
func Partial(r *http.Request) bool {
	return isHTMX(r) && r.Header.Get(hxHistoryRestore) != "true"
}

// VaryByHTMX tells caches that the response differs for htmx requests.
func VaryByHTMX(w http.ResponseWriter) { w.Header().Set("Vary", hxRequest) }

// Trigger adds an event to the HX-Trigger response header, keeping the events added before, so a
// handler can e.g. refresh the sidebar and show a toast in the same response. It must be called
// before the response is written.
func Trigger(w http.ResponseWriter, event string, detail map[string]string) {
	events := map[string]any{}
	if existing := w.Header().Get(hxTrigger); existing != "" {
		_ = json.Unmarshal([]byte(existing), &events) // only Trigger writes the header, always as JSON
	}

	events[event] = detail

	payload, _ := json.Marshal(events) // maps of strings always marshal
	w.Header().Set(hxTrigger, string(payload))
}

// Notify shows message as a toast once the response arrives, also for error responses: htmx
// handles HX-Trigger before deciding whether to swap.
func Notify(w http.ResponseWriter, level, message string) {
	Trigger(w, eventNotify, map[string]string{"level": level, "message": message})
}

// ReplaceURL sets the address bar to url, without a new history entry.
func ReplaceURL(w http.ResponseWriter, url string) {
	w.Header().Set(hxReplaceURL, url)
}

// AskToConfirm answers a delete that needs name typed: the page reopens the confirm dialog, asking
// for the name and showing message. No toast: the dialog says it.
func AskToConfirm(w http.ResponseWriter, name, message string) {
	Trigger(w, eventConfirmRequired, map[string]string{"name": name, "message": message})
	http.Error(w, message, http.StatusUnprocessableEntity)
}
