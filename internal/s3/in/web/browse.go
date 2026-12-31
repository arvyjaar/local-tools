package web

import (
	"net/http"
	"strconv"
	"strings"

	"local-tools/internal/s3/app"
	"local-tools/internal/ui"
)

// browse renders the full page, or only the content for htmx navigation.
func (h *Handler) browse(w http.ResponseWriter, r *http.Request) {
	ui.VaryByHTMX(w)

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit")) // the service keeps it within bounds

	listing, err := h.app.Browse.List(r.Context(), r.URL.Query().Get("prefix"), query(r), limit)
	if err != nil {
		h.fail(w, r, err)

		return
	}

	if ui.Partial(r) {
		h.renderContent(w, r, listing)

		return
	}

	tree, err := h.app.Browse.Tree(r.Context(), "", listing.Prefix)
	if err != nil {
		h.fail(w, r, err)

		return
	}

	v := buildListing(listing)
	v.Tree = buildTree(tree)
	html, renderErr := h.renderer.Page(v)
	ui.WriteHTML(w, r, h.log, http.StatusOK, html, renderErr)
}

// search renders the results for ?q below ?prefix, or the folder listing when q is empty. The query
// goes into the address bar, so a reload or a shared link shows the same results.
func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	listing, err := h.app.Browse.List(r.Context(), r.URL.Query().Get("prefix"), query(r), app.PageSize)
	if err != nil {
		h.fail(w, r, err)

		return
	}

	ui.ReplaceURL(w, browseQueryURL(listing.Prefix, listing.Query))
	html, renderErr := h.renderer.Render("results", buildListing(listing))
	ui.WriteHTML(w, r, h.log, http.StatusOK, html, renderErr)
}

func query(r *http.Request) string { return strings.TrimSpace(r.URL.Query().Get("q")) }

// showFolder renders folder prefix after a change and puts it in the address bar. The change may
// have been made from search results, which list files from other folders than the one in the URL.
func (h *Handler) showFolder(w http.ResponseWriter, r *http.Request, prefix string) {
	listing, err := h.app.Browse.List(r.Context(), prefix, "", app.PageSize)
	if err != nil {
		h.fail(w, r, err)

		return
	}

	ui.ReplaceURL(w, browseURL(prefix))
	h.renderContent(w, r, listing)
}

func (h *Handler) renderContent(w http.ResponseWriter, r *http.Request, listing app.Listing) {
	v := buildListing(listing)
	v.Partial = true
	html, renderErr := h.renderer.Render("content", v)
	ui.WriteHTML(w, r, h.log, http.StatusOK, html, renderErr)
}
