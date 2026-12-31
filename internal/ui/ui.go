// Package ui is the shell around the sections of the app, and the parts they share: layout,
// navigation, toasts, dialogs, tables (static/ui.js and static/ui.css) and htmx helpers.
//
// Results and errors are shown as toasts, sent as "notify" events in the HX-Trigger header (see
// htmx.go); htmx does not swap error responses, so the page stays as it was.
package ui

import (
	"embed"
	"io"
	"io/fs"
	"net/http"

	"github.com/rs/zerolog"
)

//go:embed templates static
var assets embed.FS

// Section is an entry of the navigation.
type Section struct {
	Icon string
	Name string
	Path string // address of its start page, ending in "/"; everything it serves is below
}

type Shell struct {
	sections []Section
	log      zerolog.Logger
}

func NewShell(log zerolog.Logger, sections ...Section) *Shell {
	return &Shell{sections: sections, log: log}
}

// Mount registers what belongs to no section: the shared static files, the health check, and the
// root address, which leads to the first section. With a query it leads to formerRoot, the section that
// used to be at the root, so that old links into it still work.
func (s *Shell) Mount(mux *http.ServeMux, formerRoot Section) {
	static, _ := fs.Sub(assets, "static")

	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		target := s.sections[0].Path
		if r.URL.RawQuery != "" {
			target = formerRoot.Path + "?" + r.URL.RawQuery
		}

		http.Redirect(w, r, target, http.StatusFound)
	})
}

// Unavailable serves a page, at every address of section, that lists the settings to fix.
func (s *Shell) Unavailable(section Section, problems []string) (http.Handler, error) {
	renderer, err := s.Renderer(section, assets, "templates/unavailable.html")
	if err != nil {
		return nil, err
	}

	data := struct {
		Name     string
		Problems []string
	}{section.Name, problems}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		html, err := renderer.Page(data)
		WriteHTML(w, r, s.log, http.StatusServiceUnavailable, html, err)
	}), nil
}
