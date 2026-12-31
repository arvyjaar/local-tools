package web

import (
	"net/http"

	"local-tools/internal/docker/app"
	"local-tools/internal/ui"
)

// macUsage renders how much of the Mac's resources is used; the sidebar keeps asking for it.
func (h *Handler) macUsage(w http.ResponseWriter, r *http.Request) {
	usage, err := app.ReadMacUsage(r.Context())
	if r.Context().Err() != nil { // the page is gone
		return
	}

	if err != nil {
		h.log.Error().Ctx(r.Context()).Err(err).Msg("mac usage failed")
		html, renderErr := h.renderer.Render("mac-error", nil)
		ui.WriteHTML(w, r, h.log, http.StatusOK, html, renderErr)

		return
	}

	html, renderErr := h.renderer.Render("mac-usage", buildMac(usage))
	ui.WriteHTML(w, r, h.log, http.StatusOK, html, renderErr)
}
