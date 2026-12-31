package web

import (
	"errors"
	"fmt"
	"net/http"

	"local-tools/internal/docker/app"
	"local-tools/internal/ui"
)

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var confirm app.ConfirmRequired
	var denied app.RemovalDenied
	var busy app.MachineBusy
	status := http.StatusUnprocessableEntity
	var message string
	switch {
	case errors.As(err, &confirm):
		ui.AskToConfirm(w, confirm.Name, "Volume data cannot be recovered.")
		return
	case errors.As(err, &denied):
		message = fmt.Sprintf("%q cannot be removed: %s", denied.Name, blockMessage(denied.Reason, denied.Cluster, denied.UsedBy))
	case errors.Is(err, app.ErrEmptySelection):
		message = "Select something to remove."
	case errors.Is(err, app.ErrResourceMissing):
		message = "The selected resource no longer exists."
	case errors.Is(err, app.ErrUnknownAction):
		message = "Unknown action."
	case errors.Is(err, app.ErrMissingGroup):
		message = "Choose a Compose project or k3d cluster."
	case errors.As(err, &busy):
		message = fmt.Sprintf("Colima is busy with another %s.", busy.Action)
	case app.NotRunning(err):
		status, message = http.StatusServiceUnavailable, "Docker is not running."
	default:
		h.backendFailure(w, r, err, "The Docker operation failed. Check the Local Tools log.")
		return
	}
	ui.Fail(w, r, status, message)
}

func (h *Handler) backendFailure(w http.ResponseWriter, r *http.Request, err error, message string) {
	h.log.Error().Ctx(r.Context()).Str("path", r.URL.Path).Err(err).Msg("Docker request failed")
	ui.Fail(w, r, http.StatusBadGateway, message)
}
