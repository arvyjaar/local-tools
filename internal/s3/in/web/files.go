package web

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"

	"local-tools/internal/s3/app"
	"local-tools/internal/ui"
)

// upload streams each file part straight to S3, so neither memory nor disk holds whole files.
func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	prefix, err := app.CleanPrefix(r.URL.Query().Get("prefix"))
	if err != nil {
		h.fail(w, r, err)

		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, h.maxUploadBytes)

	reader, err := r.MultipartReader()
	if err != nil {
		ui.Fail(w, r, http.StatusBadRequest, "Expected a multipart upload.")

		return
	}

	var uploaded []string

	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			status, message := http.StatusBadRequest, "Invalid multipart upload."
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				status, message = h.failure(r, err)
			}
			ui.Fail(w, r, status, uploadMessage(uploaded, message))

			return
		}

		if part.FormName() != "files" || part.FileName() == "" {
			continue
		}

		name := path.Base(part.FileName()) // browsers may send a path; keep only the file name

		if err = h.app.Files.Upload(r.Context(), prefix, name, part, part.Header.Get("Content-Type")); err != nil {
			status, message := h.failure(r, err)
			ui.Fail(w, r, status, uploadMessage(uploaded, message))

			return
		}

		uploaded = append(uploaded, name)
	}

	if len(uploaded) == 0 {
		ui.Fail(w, r, http.StatusUnprocessableEntity, "Choose at least one file.")

		return
	}

	ui.Notify(w, ui.LevelSuccess, fmt.Sprintf("Uploaded %s.", strings.Join(uploaded, ", ")))
	h.showFolder(w, r, prefix)
}

func uploadMessage(uploaded []string, message string) string {
	if len(uploaded) == 0 {
		return message
	}
	return fmt.Sprintf("Uploaded %s, then failed. %s", strings.Join(uploaded, ", "), message)
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")

	obj, err := h.app.Files.Download(r.Context(), key)
	switch {
	case errors.Is(err, app.ErrInvalidPath):
		http.Error(w, "Invalid path.", http.StatusBadRequest)

		return
	case errors.Is(err, app.ErrNotFound):
		http.NotFound(w, r)

		return
	case err != nil:
		h.log.Error().Ctx(r.Context()).Str("key", key).Err(err).Msg("download failed")
		http.Error(w, "download failed", http.StatusBadGateway)

		return
	}
	defer func() {
		if err := obj.Body.Close(); err != nil {
			h.log.Warn().Ctx(r.Context()).Err(err).Msg("closing download failed")
		}
	}()

	w.Header().Set("Content-Type", obj.ContentType)
	w.Header().Set("Content-Length", fmt.Sprint(obj.Size))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(key)}))

	if _, err = io.Copy(w, obj.Body); err != nil {
		h.log.Warn().Ctx(r.Context()).Str("key", key).Err(err).Msg("download interrupted")
	}
}
