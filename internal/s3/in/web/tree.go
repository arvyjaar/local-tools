package web

import (
	"errors"
	"net/http"

	"local-tools/internal/s3/app"
	"local-tools/internal/ui"
)

// tree renders the subfolders of ?prefix for lazy expansion, or with ?open the whole tree expanded
// down to that folder (used when the user navigates to a folder the sidebar has not loaded yet).
func (h *Handler) tree(w http.ResponseWriter, r *http.Request) {
	level, err := h.app.Browse.Tree(r.Context(), r.URL.Query().Get("prefix"), r.URL.Query().Get("open"))
	if err != nil {
		h.fail(w, r, err)

		return
	}

	html, renderErr := h.renderer.Render("tree", buildTree(level))
	ui.WriteHTML(w, r, h.log, http.StatusOK, html, renderErr)
}

// folderStats renders the size and modified cells of folder ?key. Folder rows request it once they
// scroll into view (or when the listing is sorted by size or date), since totals need a full
// listing of the folder.
func (h *Handler) folderStats(w http.ResponseWriter, r *http.Request) {
	folder := folderParam(r)

	stats, err := h.app.Stats.FolderStats(r.Context(), folder)
	if errors.Is(err, app.ErrInvalidPath) {
		http.Error(w, "Invalid path.", http.StatusBadRequest)

		return
	}

	if err != nil {
		h.log.Error().Ctx(r.Context()).Str("folder", folder).Err(err).Msg("folder stats failed")
		html, renderErr := h.renderer.Render("stats-error", nil)
		ui.WriteHTML(w, r, h.log, http.StatusOK, html, renderErr)

		return
	}

	html, renderErr := h.renderer.Render("stats", buildStats(stats))
	ui.WriteHTML(w, r, h.log, http.StatusOK, html, renderErr)
}

// foldersChanged tells the page, via an htmx event, to reload that folder's subtree in the sidebar.
func foldersChanged(w http.ResponseWriter, prefix string) {
	ui.Trigger(w, eventFoldersChanged, map[string]string{"prefix": prefix})
}
