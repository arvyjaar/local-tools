# Web UI and rendering

Keep the server-rendered htmx workflow. Follow `internal/docker/in/web/page.go` for full pages and partial navigation, and `internal/s3/in/web/tree.go` for named fragments. Group handlers by use case inside the web adapter.

## Standardize handler and view file organization

Keep routes and construction in `web.go`, HTTP error mapping in `errors.go`, and page selection in `page.go` where applicable. Put loaders and handlers in `<feature>.go`. Put view structs and data-only builders in `<feature>_view.go` or the shared section `view.go`. Keep closely related resource views together. Use named `build…` functions for transformations. The architecture tests inspect these boundaries.

## Trace a request

| Step | Owner | Contract |
| --- | --- | --- |
| Load | HTTP handler | Parse transport inputs, pass the request context to the service, map application errors. |
| Prepare | View builder in `in/web` | Turn Go results into labels, URLs, formatted sizes, visibility flags and other presentation data. |
| Render | `internal/ui/renderer.go` | `Page(view)` wraps a view in the shared layout. `Render(name, view)` executes a named template. Both return `([]byte, error)`. |
| Respond | Handler, `internal/ui/response.go` and `htmx.go` | Choose status and htmx headers, handle render errors, write the response and log failures. |

The S3 tree handler demonstrates the boundary.

```go
level, err := h.app.Browse.Tree(r.Context(), r.URL.Query().Get("prefix"), r.URL.Query().Get("open"))
if err != nil {
    h.fail(w, r, err)
    return
}

html, renderErr := h.renderer.Render("tree", buildTree(level))
ui.WriteHTML(w, r, h.log, http.StatusOK, html, renderErr)
```

- Keep view builders independent of HTTP and htmx. Use typed view structs and small functions such as `buildMachine`, `buildImages` and `buildTree`. Reuse plain data when it already fits. Resolve policy in the application before returning results. For example, `buildListing(listing)` consumes the protection decisions on each listed entry. Even a read-only service parameter couples a view builder to business behavior. Keep external calls in the loading step.
- Keep markup, htmx attributes, loops, component inclusion and simple visibility flags in templates. Prepare calculations, state comparisons, policy decisions and template selection in Go. A hidden button provides no authorization. Recheck the rule in the application on direct requests.
- Use `html/template` escaping and buffer the whole result. Return no partial HTML on error. Keep requests, response writers, status codes, htmx events and logging out of the renderer. Bind Docker layout slots with `WithBlock` during initialization.
- Pass HTML and the render error together to `ui.WriteHTML`. Use the handler’s error mapping and `ui.Fail` for request failures. Preserve successful mutation outcomes when a later refresh fails, clear stale navigation and success headers, and show a safe message. Keep downloads streaming.

## Preserve navigation and request ownership

- For a new section follow existing registration, asset paths and shell integration. Use full navigation between tools because scripts and sidebars differ. For a Docker page check the page list, loader, route and template binding together.
- Use `ui.Partial(r)` to choose fragments on boosted requests and full pages on history restoration. Call `ui.VaryByHTMX(w)` when the response depends on the htmx request header. Verify title, URL, sidebar and content together.
- For navigation and search, make the latest intent win. Use a common `hx-sync` owner when triggers compete. Separate links with `this:replace` cannot coordinate with one another.
- Let mutations finish and report their outcome. Apply refreshed content only if the originating view is still relevant. Check the folder, query and navigation sequence, including a trip away and back. Keep uploads outside replaceable content and retain the original destination.
- Handle disconnected senders, discard obsolete polling responses and avoid duplicate notifications. Events in `HX-Trigger` can fire before `htmx:beforeSwap`.

## Keep components independent

Scope selectors, styles, listeners and state to their feature. Prefer native JavaScript modules. Share common contracts such as notifications through the shell. For S3 folder creation, publish the changed prefix through a section event and let the tree decide how to refresh. Creation must work when the tree is absent.

- Keep tool-specific CSS and behavior local. Promote repeated markup with the same semantics to `internal/ui` with explicit template inputs. Check that shared definitions parse alongside section templates.
- Treat data attributes, form ownership, event details and swap targets as a contract. Update both sides together. Delegate events once or make initialization safe to repeat after swaps and history restoration.
- Scope table selection, range anchors, sorting, storage keys and controls to each instance. Check for document-wide selectors and fixed IDs. Share the lazy request budget across the page and release slots even when a cell disappears.

## Follow existing visual conventions

- Follow Containers for Docker resource headings, Refresh placement, toolbar, grouped rows and right-aligned sizes. Reuse the Docker selection bar. Keep warnings and estimates visible when groups collapse. Filtering clears hidden selections, while collapsing a group preserves them.
- Use the light and dark variables in `internal/ui/static/css/tokens.css`. Keep shared controls, tables and panels in their corresponding stylesheets. Use teal for active navigation and primary actions. Pair status colours with text.
- Use the shared `icon` template and local `icons.svg` symbols. Give icon-only buttons a descriptive accessible name, a tooltip and a visible focus state. Keep keyboard and touch actions reachable without hover.

## Verify the affected behavior

- Test view builders with ordinary Go values. Test escaping, layout, fragments and discarded partial output without HTTP in `internal/ui/render_test.go`. Use `httptest` for status, headers and failed refreshes in `response_test.go` and section handler tests.
- Run `make test-browser` for Docker and S3 fixture coverage when browser behavior changes. For visual changes check both colour schemes, wide and phone-sized viewports, long names, table density and horizontal overflow.
- For competing requests, delay folder A, open B, then release A. Check content, URL, title, tree and notification count. For tables, sort and select while lazy cells arrive and verify other tables remain unchanged.
- Exercise protected confirmation, cancellation, history restoration and repeated swaps where affected. Check for duplicate requests and stale controls. Report browser checks separately from behavior inferred from Go tests.
