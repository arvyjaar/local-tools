# Local Tools

A local web app for managing Docker, Colima and an S3 bucket on your Mac. Built with Go and htmx.

## Install

Install [Go](https://go.dev/dl/) (see [go.mod](go.mod) for the required version) and Apple’s Command Line Tools (`xcode-select --install`). Run these commands from the repository root.

```sh
cp -n .env.dist .env
make install
open "$HOME/Applications/Local Tools.app"
```

The app opens [localhost:8084](http://localhost:8084) in your browser. To run from the terminal instead, use `make run`. Quit the Mac app before reinstalling after code changes.

## Configure

Edit `.env` in the repository and restart Local Tools. The installed app reads settings from this folder. See [.env.dist](.env.dist) for examples.

| Setting | What to configure |
| --- | --- |
| App | `HTTP_PORT` defaults to `8084`. Set `ALLOW_SECOND_INSTANCE=true` to run another instance on a different port. |
| Docker | `COLIMA_PROFILE` defaults to `default`. Set `DOCKER_SOCKET` to override `~/.colima/<profile>/docker.sock`. |
| S3 | Set `S3_ENDPOINT`, `S3_BUCKET`, `S3_ACCESS_KEY_ID` and `S3_SECRET_ACCESS_KEY`. Docker works without S3 credentials. |
| S3 connection | `S3_REGION` is optional. An endpoint’s `http://` or `https://` scheme overrides `S3_USE_SSL` (default `true`). |
| S3 writes | `MAX_UPLOAD_MB` defaults to `1024` per request. `S3_CREATE_BUCKET` defaults to `false`. List folders in `PROTECTED_PREFIXES` to require typed deletion confirmation, e.g. `archive/,backups/`. |

For a local S3 sandbox, start Docker, run `make rustfs-up` and replace the S3 settings with the RustFS example in [.env.dist](.env.dist). Stop it with `make rustfs-down`.

For development, install [golangci-lint](https://golangci-lint.run/) v2.16.0 with `brew install golangci-lint`. Run `make check-architecture` for lint and boundary tests, `make lint` for lint alone, or `make lint-fix` to apply automatic fixes.

## Architecture

**Application services return business data. View builders prepare presentation data. Renderers return HTML. Handlers own HTTP and htmx behavior.**

### Architecture boundaries

Docker and S3 each have their own adapters and services. Their handlers use the shared [renderer](internal/ui/renderer.go) to produce HTML, then set htmx headers and write the HTTP response. Arrows show who calls whom.

```text
                        ┌───────────────────┐
                        │   Browser · htmx  │
                        └───────────────────┘
                                  │
                                  ▼
                        ┌───────────────────┐
                        │    HTTP handler   │
                        │       in/web      │
                        └───────────────────┘
                                  │
          ┌───────────────────────┼───────────────────────┐
          ▼                       ▼                       ▼
┌───────────────────┐   ┌───────────────────┐   ┌───────────────────┐
│    View builder   │   │      Services     │   │      Renderer     │
│       in/web      │   │        app        │   │    internal/ui    │
└───────────────────┘   └───────────────────┘   └───────────────────┘
                                  │
                                  ▼
                        ┌───────────────────┐
                        │  Driven adapters  │
                        │        out        │
                        └───────────────────┘
```

### Project structure

```text
internal/
├── docker/
│   ├── in/
│   │   └── web/                # Driving adapter
│   │       ├── page.go         # HTTP handlers and page selection
│   │       ├── cleanup.go      # Cleanup loader and action handler
│   │       ├── cleanup_view.go # View models and view builder
│   │       ├── templates/      # HTML with htmx attributes
│   │       └── static/         # CSS and JavaScript
│   ├── app/                    # Application services and business rules
│   │   ├── application.go      # Service wiring
│   │   └── cleanup.go          # Cleanup preview and execution
│   └── out/                    # Driven adapters for Docker, Colima and macOS
├── s3/                         # Same in/, app/ and out/ structure
└── ui/
    ├── renderer.go             # View model → HTML
    ├── response.go             # HTTP responses and errors
    ├── htmx.go                 # htmx headers and events
    └── ...
```

### Request flow · Docker cleanup

Opening the cleanup page through htmx requests a preview. Nothing is deleted.

```mermaid
sequenceDiagram
    participant B as Browser
    participant H as Handler
    participant S as Cleanup service
    participant V as View builder
    participant R as Renderer

    B->>H: GET /docker/cleanup
    H->>S: Preview(ctx)
    S-->>H: app.CleanupPreview
    H->>V: buildCleanup(preview)
    V-->>H: cleanupView
    H->>R: Render("content", v)
    R-->>H: HTML fragment
    H-->>B: 200 OK · HTML · Vary: HX-Request
```

For a direct visit, the [handler](internal/docker/in/web/page.go) calls `renderer.Page(v)` to include the full layout. Both paths use the same [service](internal/docker/app/cleanup.go) and [view builder](internal/docker/in/web/cleanup_view.go).
