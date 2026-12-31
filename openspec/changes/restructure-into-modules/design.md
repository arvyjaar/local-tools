# Design

## Context

See proposal.md for motivation. What shapes the approach:

- `internal/web/server.go` (about 900 lines) holds handlers, delete rules, tree building and rendering. `internal/storage` is already a clean S3 adapter.
- `internal/web/server_test.go` tests through HTTP with a fake store. It covers most S3 behaviour, so it is the safety net for the move.
- `app.js` is mostly generic, but selection, sorting and the loading bar refer to S3 element ids and URLs.
- A Docker section follows in the next change, and a Kubernetes section probably later.

## Goals / Non-Goals

**Goals:**
- A new section can be added without touching another section.
- Business rules can be read and tested without HTTP.

**Non-Goals:**
- A plugin system, or placeholders for sections that do not exist yet.
- Redesigning the S3 pages.
- Autostart at login.

## Decisions

### 1. Layout: one module per section

```
main.go, s3.go            config from env, wiring
internal/
  server/                 port, loopback listener, host and origin checks
  ui/                     shell layout, shared templates, static files, htmx helpers
  s3/
    app/                  Service: listing, tree, delete rules, protection, stats cache
    in/web/               handlers, S3 templates, s3.js, s3.css
    out/minio/            today's internal/storage
```

```
in/web --> app <-- out/minio        main.go wires them
   |
   +-----> ui
```

Allowed imports:
- Sections never import each other; `ui` imports no section.
- `app` never imports `in`, `ui` or `net/http`.
- `in` and `out` never import each other.

A Go test reads the imports of all packages below `internal/` and fails on a violation. Separate Go modules would enforce the same but add tooling for one binary.

### 2. Interfaces only where there are two implementations

`Store` stays an interface because the tests use a fake for it. It moves to `s3/app`, where it is used, together with the types it mentions (`Entry`, `FolderStats`, `Object`, `ErrNotFound`). `Service` is a concrete type that `in/web` uses directly.

The rule for later sections: use concrete types until a second implementation exists. A section without such an interface may let `app` import its `out` package, so the import test does not forbid that direction.

### 3. Rules move out of the handlers

`in/web` parses requests, calls `Service`, and turns results into templates and htmx events. `Service` owns path validation, protection, `withoutNested`, the tree and the stats cache with its invalidation.

The delete check returns a typed error, `ConfirmRequired{Name, Message}`, instead of writing a response. The handler turns it into the `confirm-required` event with status 422, as today.

### 4. Shell: shared layout, sections fill the blocks

`ui` embeds the layout and the shared parts. A section passes its own template files and functions, and gets a renderer combining both. It defines the blocks `title`, `sidebar`, `content` and `extra` (S3 uses the last one for uploads).

The layout receives the list of sections (name, path), the current one, and the section's own data. `main.go` builds that list.

Links between sections do a full page load (`hx-boost="false"`), because sidebars and scripts differ. Within a section, navigation works as today.

### 5. Full paths in routes

Handlers register full paths such as `GET /s3/files`, and one constant holds `/s3`. The alternative, `http.StripPrefix`, keeps the routes shorter, but addresses in tests and logs would then differ from the real ones.

`GET /{$}` redirects to the first section with the query kept, which also covers old folder and search links. Shared assets are served from `/static/`, S3 assets from `/s3/static/`.

### 6. Generic page script

`app.js` splits into `ui.js` (shared) and `s3.js` (uploads, drag and drop, folder tree). The shared code finds elements by data attributes instead of S3 ids:

| Behaviour | Today | Shared version |
|---|---|---|
| Selection label | last path segment of the key | `data-label` on the checkbox |
| Folders above files | looks for `.folder` | `data-sort-group` on the row |
| Late cell values | `/folders/stats` URL | any cell with `data-lazy`, re-sorted when it arrives |
| Remembered sorting | one `sort` key | one key per table name |
| Reset on close | `#new-folder` | `data-reset-on-close` on the dialog |

CSS splits the same way. There is still no JavaScript build step.

### 7. Settings errors belong to the section

`main.go` reads the S3 settings into either a config or a list of problems. With problems, it registers a handler for `/s3/` that shows them inside the shell with status 503. Messages name the variables and never contain credential values.

An invalid `PROTECTED_PREFIXES` also disables the section, so it never runs without its protection.

With `S3_CREATE_BUCKET=true`, the bucket is created in the background, so startup never waits for S3. It keeps trying, with 10 seconds per attempt and the first failure logged, because S3 may only become reachable later. Until then an unreachable S3 shows up as an ordinary request error.

### 8. Loopback only, with browser checks

The server listens on `127.0.0.1:$HTTP_PORT`. There is no setting for another address: the app has no login, and nobody asked to share it.

Loopback alone does not stop a website open in the user's browser, so two checks wrap all routes:
- **Host check**: only `localhost`, `127.0.0.1` and `[::1]`, with any port. Stops DNS rebinding.
- **Origin check**: `http.CrossOriginProtection` from the standard library rejects unsafe methods from other origins. No tokens in forms are needed.

### 9. Detecting a used port

On macOS, a program can listen on `127.0.0.1:8084` while another holds `*:8084`, so listening may succeed even with the old container running. Requests to `localhost` could then reach either one.

Before listening, the app therefore tries to connect to the port on `127.0.0.1` and `[::1]`. If anything answers, it exits with the "port in use" error. A failing listen gives the same error.

### 10. RustFS stays, only for tests

`compose.yaml` keeps just the `rustfs` service, with its ports published on `127.0.0.1`. `make rustfs-up` and `make rustfs-down` control it, and `make test-integration` needs it. `.env.dist` shows the values for pointing the app at it. Deleting RustFS would leave the S3 adapter without any test against a real server.

`make run` works without a `.env` file, since S3 settings are no longer required to start.

## Risks / Trade-offs

- [S3 behaviour changes by accident during the move] → Move in small steps with tests passing after each. Apart from the URLs, existing test expectations stay as they are.
- [`app.js` has no automated tests] → Check uploads, drag and drop, selection, sorting, protected deletes and the back button by hand; tasks.md lists them.
- [Manual checks could touch real data, since `.env` may point at a real bucket] → Do them against RustFS only.
- [Old download links break] → Accepted, since they only ever pointed at this Mac.
- [The remembered sort order resets once] → Accepted.

## Migration Plan

1. Before changing `compose.yaml`, remove the old container with `make down`. Afterwards compose no longer knows the `app` service.
2. Start the app with `make run`. The existing `.env` keeps working.
3. To roll back, check out the previous commit and run `make up`.
