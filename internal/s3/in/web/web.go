// Package web serves the pages of the S3 section. Every change re-renders the "content" fragment for
// the folder the user is in.
package web

import (
	"embed"
	"io/fs"
	"net/http"

	"local-tools/internal/s3/app"
	"local-tools/internal/ui"

	"github.com/rs/zerolog"
)

//go:embed templates static
var assets embed.FS

// eventFoldersChanged {prefix} makes s3.js reload that folder's subtree in the sidebar.
const eventFoldersChanged = "folders-changed"

type Handler struct {
	app            *app.Application
	renderer       *ui.Renderer
	log            zerolog.Logger
	maxUploadBytes int64
}

func New(application *app.Application, shell *ui.Shell, log zerolog.Logger, maxUploadBytes int64) (*Handler, error) {
	renderer, err := shell.Renderer(Section, assets, "templates/*.html")
	if err != nil {
		return nil, err
	}

	return &Handler{app: application, renderer: renderer, log: log, maxUploadBytes: maxUploadBytes}, nil
}

// Mount registers the section's routes, all below base.
func (h *Handler) Mount(mux *http.ServeMux) {
	static, _ := fs.Sub(assets, "static")

	mux.Handle("GET "+base+"/static/", http.StripPrefix(base+"/static/", http.FileServerFS(static)))
	mux.HandleFunc("GET "+base+"/{$}", h.browse)
	mux.HandleFunc("GET "+base+"/search", h.search)
	mux.HandleFunc("GET "+base+"/tree", h.tree)
	mux.HandleFunc("POST "+base+"/folders", h.createFolder)
	mux.HandleFunc("DELETE "+base+"/folders", h.deleteFolder)
	mux.HandleFunc("POST "+base+"/folders/protection", h.setProtection)
	mux.HandleFunc("GET "+base+"/folders/stats", h.folderStats)
	mux.HandleFunc("POST "+base+"/files", h.upload)
	mux.HandleFunc("GET "+base+"/files", h.download)
	mux.HandleFunc("DELETE "+base+"/files", h.deleteFile)
	mux.HandleFunc("POST "+base+"/delete", h.deleteSelected)
}
