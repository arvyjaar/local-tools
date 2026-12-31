---
name: local-tools-architecture
description: Design, implement, refactor or review Local Tools features using the repository’s simplified hexagonal architecture. Use for code reviews with an evidence-based architecture checklist, new tools, Docker and S3 workflows, Go application services, error wrapping, error naming, boundary logging, adapter boundaries, dependency wiring, HTML rendering and htmx interactions.
---

# Local Tools architecture

Trace one relevant workflow from the root section file through the driving adapter, application service and driven adapter. Start with the architecture notes in `README.md`, the affected tool’s `app/application.go` and the boundaries in `internal/imports_test.go`. Check the current implementation before acting on older examples or review findings.

- For new tools, service changes, dependencies, caches or background work, read [Services and wiring](references/services.md).
- For handlers, view models, templates, HTTP responses, htmx or browser behavior, read [Web UI and rendering](references/ui.md).
- Read both for a change that spans the application and web layers.
- When defining, returning, wrapping, translating, logging or reviewing Go errors, read [Go error wrapping](references/errors.md).

## Review against the architecture

For every code or architecture review, read [Architecture review checklist](references/review.md) and report the checklist with evidence. Put actionable findings first. Run `make check-architecture` for the mechanical checks. A green test run alone cannot establish that a view builder is independent or that an error is safe to show.

## Keep the hexagon recognizable

Each independent tool owns one section under `internal/<tool>/`.

| Location | Role | Owns |
| --- | --- | --- |
| `in/web` | Driving adapter | Parse requests, call services, prepare view models, choose pages or fragments, map outcomes to HTTP and htmx. |
| `app` | Application | Group services in one `Application`. Own business types, validation, protection rules, use cases and coordination. |
| `out/<system>` | Driven adapter | Translate SDKs, sockets, commands, serialization and system failures into operations the tool needs. |

Keep production input and output adapters independent. Keep `app` free of HTTP, htmx, templates, presentation formatting and input adapters. Return Go values and errors. A future driving adapter should be able to call the same services directly.

Keep shared packages such as `internal/ui` and `internal/server` independent of individual tools. Never reach into another tool’s handlers, storage, state or DOM. Register tools at the root and keep a missing optional dependency local to its tool. If coordination across tools is explicitly needed, coordinate at the root through narrow operations.

## Make ownership explicit

1. Configure external clients in the root tool file. Pass them to `app.NewApplication`, then pass the assembled application to `web.New`.
2. Group related operations on a service with an explicit constructor and private fields. Keep stateless rules as functions. Compose services manually once per application.
3. Call the relevant service directly, for example `h.app.Inventory.Containers(ctx)`. Keep `Application` a typed group of services. Pass each service only the dependencies it uses.
4. Give each mutable resource one owner. Share a capability by injecting its owner. Keep synchronization, invalidation and job lifecycle inside that owner.
5. Build presentation data from values alone in `in/web`. Keep services, handlers, requests, I/O and mutable state out of view builders. Renderers return complete HTML bytes or an error. Handlers and response helpers own HTTP and htmx behavior.

## Log failures once at the boundary

Add operation context where it helps. Preserve intended causes with `%w` and translate private vendor details in the driven adapter. Keep loggers out of application services, driven adapters, view builders and renderers. Inject a `zerolog.Logger` at the boundary and use a fixed message with safe structured fields. Preserve the startup JSON fields `message` and `url` used by the macOS launcher. Never put technical causes in public responses.

## Choose current versions

Use the newest stable APIs, SDKs, dependencies, runtimes and tools compatible with the feature and environment. Verify releases and breaking changes against official sources before copying a version. Negotiate the highest mutually supported version where available. Update decoding, examples, fixtures and tests together. Document constraints that require an older version.

## Verify the affected boundaries

Run `make lint` before completing Go changes. For every review, run `make check-architecture`, which includes lint. Treat failures or missing tooling as blockers to a clean verdict. Use `make lint-fix` only when editing, inspect the diff and rerun lint. Fix causes before considering a narrowly scoped, explained exception.

Keep the depguard rules in `.golangci.yml` aligned with `internal/imports_test.go`. New internal packages start with standard library access only. When adding a tool, explicitly allow its intended dependencies in the tool and layer rules. Extend `internal/depguard_test.go` with allowed and forbidden examples in both directions. Keep standard library denials separate from `$gostd` allowlists. Preserve the adapter wiring exception for tests within one tool.

Run focused tests during development. For dependency changes run `go test ./internal`. For changes spanning layers or tools run `go test -count=1 ./...` and `go vet ./...`. Run the race detector on affected concurrent packages. Use disposable fixtures for integration and browser checks.

For reviews, identify concrete failures or maintenance costs with file references. Check hidden coupling through shared state, configuration, CSS, events and job lifetimes as well as package imports. Report which checks ran and what remains unverified.
