package web

import (
	"fmt"
	"net/http"
	"strings"

	"local-tools/internal/s3/app"
	"local-tools/internal/ui"
)

func (h *Handler) createFolder(w http.ResponseWriter, r *http.Request) {
	parent, err := app.CleanPrefix(r.URL.Query().Get("prefix"))
	if err != nil {
		h.fail(w, r, err)

		return
	}

	name := strings.TrimSpace(r.FormValue("name"))
	protected := r.FormValue("protected") == "true"

	if err = h.app.Folders.Create(r.Context(), parent, name, protected); err != nil {
		h.fail(w, r, err)

		return
	}

	notice := fmt.Sprintf("Created folder %q.", name)
	if protected {
		notice = fmt.Sprintf("Created protected folder %q.", name)
	}

	ui.Notify(w, ui.LevelSuccess, notice)
	foldersChanged(w, parent)
	h.showFolder(w, r, parent)
}

// setProtection sets or clears the protected flag of folder ?key, as ?protected=true|false.
func (h *Handler) setProtection(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()["protected"]
	if len(values) != 1 || (values[0] != "true" && values[0] != "false") {
		ui.Fail(w, r, http.StatusBadRequest, "protected must be true or false")
		return
	}
	folder, protected := folderParam(r), values[0] == "true"

	if err := h.app.Folders.SetProtected(r.Context(), folder, protected); err != nil {
		h.fail(w, r, err)

		return
	}

	notice := fmt.Sprintf("Protected %q: deleting it now requires typing its name.", app.ConfirmName(folder))
	if !protected {
		notice = fmt.Sprintf("Removed protection from %q.", app.ConfirmName(folder))
	}

	h.folderChanged(w, r, folder, notice)
}

// folderParam reads folder ?key in its clean form. An invalid one becomes "", which the service
// refuses for every change.
func folderParam(r *http.Request) string {
	folder, _ := app.CleanPrefix(r.URL.Query().Get("key"))

	return folder
}

// folderChanged reports a change to folder and shows its parent, where the folder is listed.
func (h *Handler) folderChanged(w http.ResponseWriter, r *http.Request, folder, notice string) {
	parent := app.ParentPrefix(folder)

	ui.Notify(w, ui.LevelSuccess, notice)
	foldersChanged(w, parent)
	h.showFolder(w, r, parent)
}
