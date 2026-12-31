# Application services and dependency wiring

## Trace the two construction steps

The composition root owns environment settings, validation, external clients, registration and handling unavailable tools. Follow `main.go`, `docker.go` and `s3.go`. Keep credentials and sensitive payloads out of logs. S3 collects configuration problems and can serve an unavailable page while Docker continues to work.

The tool’s `app/application.go` owns the internal dependency graph. Its `NewApplication` constructor builds shared dependencies first, passes them into service constructors and returns a typed group of services. Propagate construction errors where initialization can fail. Web handlers retain that application and call the appropriate field.

| Example | Root constructs | Application constructs and shares |
| --- | --- | --- |
| Docker | `engine.New(socket)`, `colima.New(profile)` | One `UsageService` for size reads, removal, cleanup and machine changes. `MachineService` owns the Colima job. |
| S3 | `minio.New(cfg.Config)` | One `ProtectionService` for browsing, folder operations and deletion. One `StatsService` shared by readers and writers. |

Use the live constructors as examples. Keep one application instance per configured tool across requests. Avoid package globals, service lookups, hidden environment reads and dependency injection frameworks.

## Add a use case

1. Find the service that already owns the relevant decisions and state. Docker groups resource listings under `Inventory`, container actions under `Containers` and cleanup under `Cleanup`. S3 groups uploads and downloads under `Files`.
2. Add a method there when the responsibility fits. For a distinct responsibility, add a named service struct, a `New…Service` constructor and a field on `Application`. Wire it in `NewApplication`. Use private fields for explicit dependencies. Keep pure calculations and shared policies as plain functions where possible.
3. Put new protocol operations in the relevant driven adapter. Reuse plain values where meanings match. Translate vendor-specific representations at that boundary. Keep files grouped by use case inside the existing layers. Introduce another package or abstraction only for a concrete benefit.
4. Enforce validation and protection in the service for every caller. Recheck destructive actions against fresh state. Preserve typed confirmation and partial outcomes so a retry can avoid repeating completed work.
5. Share the underlying rule or operation when workflows overlap. Docker cleanup and removal both use fresh snapshots and the same removal operation. Keep each workflow’s selection, confirmation and reporting independent. Put multi-step coordination in an explicit application function.

## Choose the dependency direction

- Default to concrete Go dependencies. Docker services can import their own `out/engine` and `out/colima` clients directly.
- Use a small consumer-owned interface for actual alternative implementations, including a useful test store. S3 declares `app.Store`, implemented by MinIO and in-memory fixtures. The output adapter can import application types in this arrangement. Keep the import graph acyclic.
- Avoid an interface per service, pass-through repositories, mirrored types and mandatory command/query layers. A missing interface alone is insufficient grounds for a review finding.

## Separate business data from display choices

Return typed reasons, quantities, ports, resource identifiers and protection decisions. Keep labels, sentences, glyphs and HTTP status codes in the driving adapter. Treat confirmation tokens as business values because the service validates them. Return structured partial results and preserve technical causes for logging. Map expected errors to explicit public messages in each tool’s `in/web/errors.go`. Never forward an arbitrary wrapped error to the browser.

## Preserve lifecycle and failure semantics

- Pass `context.Context` through blocking calls. Respect request cancellation for request-owned work. For operations that must survive navigation, define the lifetime, timeout, cancellation and status owner. Close streams at the owning boundary.
- Keep cache synchronization and invalidation inside the owning service. Cover partial failures and in-flight reads that finish after a mutation. Bound parallel calls and keep locks away from slow external operations where practical.
- Follow [Go error wrapping](errors.md) when translating private vendor details and preserving intended causes with `%w`. Use `errors.Is` and `errors.As` for branching. Use sentinel errors for simple refusals and typed errors such as `RemovalDenied`, `MachineBusy` or `ConfirmRequired` for structured details. Map errors to safe user responses in the driving adapter and log unexpected failures once.

## Test at the right level

Exercise pure rules directly and construct individual services for focused tests. Use `internal/docker/dockertest` or the S3 in-memory store for external behavior. Assemble the full application for shared-state tests. See `TestSizesShareOneRequest` and `TestWritesInvalidateSharedFolderStats` for observable cache behavior across services. Verify invalid settings, cancellation and unaffected tools where relevant.
