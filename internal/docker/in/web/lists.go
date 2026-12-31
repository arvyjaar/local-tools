package web

import (
	"cmp"
	"context"
	"fmt"
	"net/http"

	"local-tools/internal/docker/app"
	"local-tools/internal/ui"
)

func (h *Handler) loadContainers(ctx context.Context) (any, error) {
	items, err := h.app.Inventory.Containers(ctx)
	return buildContainers(items), err
}

func (h *Handler) loadImages(ctx context.Context) (any, error) {
	items, err := h.app.Inventory.Images(ctx)
	return buildImages(items), err
}

func (h *Handler) loadVolumes(ctx context.Context) (any, error) {
	items, err := h.app.Inventory.Volumes(ctx)
	return buildVolumes(items), err
}

var actionDone = map[string]string{"start": "Started", "stop": "Stopped", "restart": "Restarted"}

// act starts, stops or restarts container ?id, as ?action.
func (h *Handler) act(w http.ResponseWriter, r *http.Request) {
	action := r.FormValue("action")

	name, err := h.app.Containers.Act(r.Context(), r.FormValue("id"), action)
	if err != nil {
		h.fail(w, r, err)

		return
	}

	ui.Notify(w, ui.LevelSuccess, fmt.Sprintf("%s %q.", actionDone[action], name))
	h.render(w, r, pageContainers)
}

// actGroup starts or stops, as ?action, all containers of compose project ?project or k3d cluster ?cluster.
func (h *Handler) actGroup(w http.ResponseWriter, r *http.Request) {
	project, cluster, action := r.FormValue("project"), r.FormValue("cluster"), r.FormValue("action")

	n, err := h.app.Containers.ActGroup(r.Context(), project, cluster, action)
	if err != nil && n > 0 {
		h.backendFailure(w, r, err, fmt.Sprintf("Changed %s before the group action failed. Refresh before retrying.", ui.Plural(n, "container")))
		return
	}
	if err != nil {
		h.fail(w, r, err)

		return
	}

	ui.Notify(w, ui.LevelSuccess, fmt.Sprintf("%s %s of %q.", actionDone[action], ui.Plural(n, "container"), cmp.Or(cluster, project)))
	h.render(w, r, pageContainers)
}

// remove removes the items given as id, one from a row's button or several from the selection.
func (h *Handler) remove(kind app.Kind, p page) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			ui.Fail(w, r, http.StatusBadRequest, "Invalid form.")

			return
		}

		removed, err := h.app.Removal.Remove(r.Context(), kind, r.Form["id"], r.Form.Get("confirm"))
		if err != nil && len(removed) > 0 {
			h.backendFailure(w, r, err, fmt.Sprintf("Removed %s before the operation failed. Refresh before retrying.", ui.Plural(len(removed), "item")))
			return
		}
		if err != nil {
			h.fail(w, r, err)

			return
		}

		what := fmt.Sprintf("%s %q", kind, removed[0])
		if len(removed) > 1 {
			what = ui.Plural(len(removed), string(kind))
		}

		ui.Notify(w, ui.LevelSuccess, fmt.Sprintf("Removed %s.", what))
		h.render(w, r, p)
	}
}

// size renders the size cell of container or volume ?id. Rows request it once they are visible.
func (h *Handler) size(w http.ResponseWriter, r *http.Request) {
	size, known, err := h.app.Usage.Size(r.Context(), app.Kind(r.FormValue("kind")), r.FormValue("id"))
	if err != nil {
		h.log.Error().Ctx(r.Context()).Err(err).Msg("sizes failed")
	}

	html, renderErr := h.renderer.Render("size", buildSize(size, known))
	ui.WriteHTML(w, r, h.log, http.StatusOK, html, renderErr)
}

// logs renders the latest output of container ?id into the side panel.
func (h *Handler) logs(w http.ResponseWriter, r *http.Request) {
	container, text, err := h.app.Containers.Logs(r.Context(), r.FormValue("id"))
	if err != nil {
		h.fail(w, r, err)

		return
	}

	html, renderErr := h.renderer.Render("logs", buildLogs(container, text))
	ui.WriteHTML(w, r, h.log, http.StatusOK, html, renderErr)
}
