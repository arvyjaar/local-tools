package web

import (
	"context"
	"net/http"

	"local-tools/internal/docker/app"
	"local-tools/internal/ui"
)

func (h *Handler) loadColima(ctx context.Context) (any, error) {
	return buildMachine(h.machine(ctx)), nil
}

func (h *Handler) machine(ctx context.Context) (app.Machine, string) {
	m, err := h.app.Machine.Status(ctx)
	if app.NotInstalled(err) {
		return m, "The colima command was not found. Install it with “brew install colima”."
	}

	if err != nil && m.Doing != "" { // expected now and then; the page keeps asking until the action ends
		return m, ""
	}

	if err != nil {
		h.log.Error().Ctx(ctx).Err(err).Msg("colima status failed")

		return m, "Could not read Colima status. Check the Local Tools log."
	}

	return m, ""
}

// colimaState renders only the state of the machine; the page asks for it while an action runs.
func (h *Handler) colimaState(w http.ResponseWriter, r *http.Request) {
	v := machineUpdate{DockerRunning: h.app.Inventory.Running(r.Context())}
	v.machineView = buildMachine(h.machine(r.Context()))

	html, renderErr := h.renderer.Render("machine-update", v)
	ui.WriteHTML(w, r, h.log, http.StatusOK, html, renderErr)
}

func (h *Handler) colimaUsage(w http.ResponseWriter, r *http.Request) {
	usage, err := h.app.Machine.Usage(r.Context())
	if err != nil {
		h.log.Error().Ctx(r.Context()).Err(err).Msg("colima usage failed")
		html, renderErr := h.renderer.Render("usage-error", nil)
		ui.WriteHTML(w, r, h.log, http.StatusOK, html, renderErr)

		return
	}

	html, renderErr := h.renderer.Render("usage", buildUsage(usage))
	ui.WriteHTML(w, r, h.log, http.StatusOK, html, renderErr)
}

// colimaAct begins ?action on Colima and shows the Colima page, which follows its progress.
func (h *Handler) colimaAct(w http.ResponseWriter, r *http.Request) {
	action := r.FormValue("action")
	done, err := h.app.Machine.Control(action)
	if err != nil {
		h.fail(w, r, err)

		return
	}

	log := h.log.With().Str("action", action).Logger()
	log.Info().Msg("colima action begins")
	go func() {
		if err := <-done; err != nil {
			log.Error().Err(err).Msg("colima action failed")
			return
		}
		log.Info().Msg("colima action done")
	}()

	ui.ReplaceURL(w, link(pageColima.Path))
	h.render(w, r, pageColima)
}
