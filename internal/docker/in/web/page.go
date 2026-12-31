package web

import (
	"context"
	"net/http"

	"local-tools/internal/docker/app"
	"local-tools/internal/ui"
)

type page struct {
	Name  string // of its template
	Title string
	Path  string
	load  func(*Handler, context.Context) (any, error) // what its template shows
}

var (
	pageContainers = page{"containers", "Containers", "/", (*Handler).loadContainers}
	pageImages     = page{"images", "Images", "/images", (*Handler).loadImages}
	pageVolumes    = page{"volumes", "Volumes", "/volumes", (*Handler).loadVolumes}
	pageCleanup    = page{"cleanup", "Cleanup", "/cleanup", (*Handler).loadCleanup}
	pageColima     = page{"colima", "Colima", "/colima", (*Handler).loadColima}

	pages = []page{pageContainers, pageImages, pageVolumes, pageCleanup, pageColima}
)

type navItem struct {
	Title, URL, Icon string
	Current          bool
}
type view struct {
	Title      string
	Pages      []navItem
	RefreshURL string
	Offline    bool
	Partial    bool // rendered as a fragment, which also updates the page title and the sidebar
	Running    bool // Docker answers
	Data       any  // from load of the page
}

func (h *Handler) show(p page) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { h.render(w, r, p) }
}

// render shows page p in its current state, or that Docker is not running.
func (h *Handler) render(w http.ResponseWriter, r *http.Request, p page) {
	v := view{Title: p.Title, Partial: ui.Partial(r), Running: h.app.Inventory.Running(r.Context())}

	var err error

	v.Data, err = p.load(h, r.Context())
	if app.NotRunning(err) {
		v.Running = false
	} else if err != nil {
		h.fail(w, r, err)

		return
	}

	v.RefreshURL = link(p.Path)
	v.Offline = !v.Running && p.Name != pageColima.Name
	for _, item := range pages {
		v.Pages = append(v.Pages, navItem{item.Title, link(item.Path), item.Name, item.Name == p.Name})
	}
	renderer := h.pages[p.Name]
	ui.VaryByHTMX(w)

	var html []byte
	if v.Partial {
		html, err = renderer.Render("content", v)
	} else {
		html, err = renderer.Page(v)
	}
	ui.WriteHTML(w, r, h.log, http.StatusOK, html, err)
}
