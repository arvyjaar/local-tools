# Proposal

## Why

The app is a single-purpose S3 manager, and its web layer mixes HTTP handling, business rules and page chrome. A second, unrelated tool (local Docker on Colima) is coming to the same UI, so the code needs strict boundaries and reusable UI parts first. That tool also has to survive Colima being stopped, so the app must run directly on the Mac instead of in a container.

## What Changes

- Split the code into modules: `internal/s3` (input adapter, application, output adapter), a shared `internal/ui`, and wiring in `main.go`. A test enforces the boundaries.
- Turn the page into a shell that hosts several sections, with S3 as the first one. Toasts, dialogs, confirmation, row selection, sorting and copying become shared UI parts.
- **BREAKING**: S3 pages move from `/` to `/s3/`. Old folder and search links redirect; old direct download links (`/files?key=...`) stop working.
- Missing or invalid S3 settings disable only the S3 section, with an explanation, instead of stopping the app.
- **BREAKING**: the app runs natively with `make run`. The `Dockerfile`, the compose `app` service, `make up` and `make down` are removed.
- **BREAKING**: the app listens on `127.0.0.1` only, so other devices can no longer reach it. It also rejects requests that other websites trigger in the browser.
- The port still comes from `HTTP_PORT`, now with one default everywhere: 8084. A port already in use gives a clear error.
- `compose.yaml` keeps only RustFS, as an optional local S3 for the integration tests.
- The Go module and binary are renamed from `s3-manager` to `local-tools`.

Out of scope: anything about Docker, Colima or Kubernetes, and new S3 features.

## Capabilities

### New Capabilities

- `app-shell`: one UI hosting independent sections: navigation, the start page, and how a section that cannot run is shown.
- `local-access`: how the app is reached on the Mac: port, loopback-only listening, and protection against requests from other websites.
- `s3-browser`: the S3 section: its addresses, the operations it offers, protected deletes, and its behaviour without valid settings.

### Modified Capabilities

None.

## Impact

- **Code**: all of `internal/web` and `internal/storage` moves; `main.go` is reduced to config and wiring. Templates, `app.js` and `style.css` are split into shared and S3 parts.
- **Tests**: existing tests move with their code. Their URLs change to `/s3/`; what they check does not.
- **Tooling**: `Makefile`, `compose.yaml`, `.env.dist` and `README.md` change; `Dockerfile` and `.dockerignore` are deleted.
- **Dependencies**: none added.
- **User**: the running `s3-manager` container has to be removed once, and bookmarks to downloads updated.
