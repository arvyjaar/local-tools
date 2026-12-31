// Package web serves the pages of the Docker section. Every change re-renders the page it was made on.
package web

import (
	"embed"
	"io/fs"
	"net/http"

	"local-tools/internal/docker/app"
	"local-tools/internal/ui"

	"github.com/rs/zerolog"
)

//go:embed templates static
var assets embed.FS

// base is the address below which the section serves everything.
const base = "/docker"

// Section is the Docker entry of the navigation.
var Section = ui.Section{Icon: "boxes", Name: "Docker", Path: base + "/"}

type Handler struct {
	app      *app.Application
	renderer *ui.Renderer
	pages    map[string]*ui.Renderer
	log      zerolog.Logger
}

func New(application *app.Application, shell *ui.Shell, log zerolog.Logger) (*Handler, error) {
	renderer, err := shell.Renderer(Section, assets, "templates/*.html")
	if err != nil {
		return nil, err
	}

	h := &Handler{app: application, renderer: renderer, log: log, pages: make(map[string]*ui.Renderer)}
	for _, p := range pages {
		h.pages[p.Name], err = renderer.WithBlock("body", p.Name)
		if err != nil {
			return nil, err
		}
	}
	return h, nil
}

func link(path string, params ...string) string {
	if len(params) == 0 {
		return base + path
	}

	return ui.WithQuery(base+path, params...)
}

// Mount registers the section's routes, all below base.
func (h *Handler) Mount(mux *http.ServeMux) {
	static, _ := fs.Sub(assets, "static")

	mux.Handle("GET "+base+"/static/", http.StripPrefix(base+"/static/", http.FileServerFS(static)))
	for _, p := range pages {
		path := p.Path
		if path == "/" {
			path += "{$}"
		}
		mux.HandleFunc("GET "+base+path, h.show(p))
	}

	mux.HandleFunc("GET "+base+"/mac", h.macUsage)
	mux.HandleFunc("GET "+base+"/size", h.size)
	mux.HandleFunc("GET "+base+"/containers/logs", h.logs)
	mux.HandleFunc("POST "+base+"/containers/act", h.act)
	mux.HandleFunc("POST "+base+"/containers/act-group", h.actGroup)
	mux.HandleFunc("POST "+base+"/containers/remove", h.remove(app.KindContainer, pageContainers))
	mux.HandleFunc("POST "+base+"/images/remove", h.remove(app.KindImage, pageImages))
	mux.HandleFunc("POST "+base+"/volumes/remove", h.remove(app.KindVolume, pageVolumes))
	mux.HandleFunc("POST "+base+"/cleanup", h.cleanup)
	mux.HandleFunc("GET "+base+"/colima/state", h.colimaState)
	mux.HandleFunc("GET "+base+"/colima/usage", h.colimaUsage)
	mux.HandleFunc("POST "+base+"/colima/act", h.colimaAct)
}
