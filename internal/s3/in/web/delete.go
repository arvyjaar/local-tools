package web

import (
	"fmt"
	"net/http"
	"path"

	"local-tools/internal/s3/app"
	"local-tools/internal/ui"
)

func (h *Handler) deleteFolder(w http.ResponseWriter, r *http.Request) {
	folder := folderParam(r)

	if err := h.app.Delete.Folder(r.Context(), folder, r.FormValue("confirm")); err != nil {
		h.fail(w, r, err)

		return
	}

	h.folderChanged(w, r, folder, fmt.Sprintf("Deleted folder %q.", folder))
}

func (h *Handler) deleteFile(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")

	if err := h.app.Delete.File(r.Context(), key, r.FormValue("confirm")); err != nil {
		h.fail(w, r, err)

		return
	}

	ui.Notify(w, ui.LevelSuccess, fmt.Sprintf("Deleted %q.", path.Base(key)))
	h.showFolder(w, r, app.ParentPrefix(key))
}

// deleteSelected deletes the files and folders selected in the listing (form values "key"), then
// shows folder ?prefix.
func (h *Handler) deleteSelected(w http.ResponseWriter, r *http.Request) {
	prefix, err := app.CleanPrefix(r.URL.Query().Get("prefix"))
	if err != nil {
		h.fail(w, r, err)

		return
	}

	if err = r.ParseForm(); err != nil {
		ui.Fail(w, r, http.StatusBadRequest, "Invalid form.")

		return
	}

	deleted, err := h.app.Delete.Selected(r.Context(), r.PostForm["key"], r.FormValue("confirm"))
	if err != nil {
		if deleted.Count > 0 {
			status, message := h.failure(r, err)
			ui.Fail(w, r, status, fmt.Sprintf("Deleted %s before the operation failed. Reload before retrying. %s", ui.Plural(deleted.Count, "item"), message))
		} else {
			h.fail(w, r, err)
		}
		return
	}

	ui.Notify(w, ui.LevelSuccess, fmt.Sprintf("Deleted %s.", ui.Plural(deleted.Count, "item")))

	if len(deleted.Parents) > 0 {
		foldersChanged(w, app.CommonFolder(deleted.Parents))
	}

	h.showFolder(w, r, prefix)
}
