package web

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"local-tools/internal/s3/app"
	"local-tools/internal/ui"
)

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var confirm app.ConfirmRequired
	if errors.As(err, &confirm) {
		ui.AskToConfirm(w, confirm.Name, confirmationMessage(confirm))
		return
	}
	status, message := h.failure(r, err)
	ui.Fail(w, r, status, message)
}

func confirmationMessage(c app.ConfirmRequired) string {
	switch {
	case c.Folder == c.Key:
		return fmt.Sprintf("%q is protected.", app.ConfirmName(c.Key))
	case strings.HasPrefix(c.Key, c.Folder):
		return fmt.Sprintf("%q is inside the protected folder %q.", app.ConfirmName(c.Key), c.Folder)
	default:
		return fmt.Sprintf("%q contains the protected folder %q.", app.ConfirmName(c.Key), c.Folder)
	}
}

// Map only recognized errors to public messages. Wrapped causes stay in the log.
func (h *Handler) failure(r *http.Request, err error) (int, string) {
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return http.StatusRequestEntityTooLarge, fmt.Sprintf("Upload exceeds the %d MB limit.", tooLarge.Limit>>20)
	case errors.Is(err, app.ErrInvalidPath):
		return http.StatusBadRequest, "Invalid path."
	case errors.Is(err, app.ErrInvalidName):
		return http.StatusUnprocessableEntity, "Choose a name of 1–255 bytes without \"/\", other than . or .."
	case errors.Is(err, app.ErrEmptySelection):
		return http.StatusUnprocessableEntity, "Select something to delete."
	case errors.Is(err, app.ErrConfigProtected):
		return http.StatusUnprocessableEntity, "This folder is protected by PROTECTED_PREFIXES."
	default:
		h.log.Error().Ctx(r.Context()).Str("path", r.URL.Path).Err(err).Msg("S3 request failed")
		return http.StatusBadGateway, "The S3 operation failed. Check the Local Tools log."
	}
}
