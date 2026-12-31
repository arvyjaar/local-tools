# Go error wrapping

## Decide what callers need to know

Define package sentinels and custom error types in the owning package’s `errors.go`. Use `Err` plus a condition or operation, for example `ErrNotFound` or `ErrLoadUser`. Avoid `Failed` and `Unable` in names. Use a typed error when callers need structured data, as with `MachineBusy{Action: ...}`.

Use a sentinel when a caller must recognize a condition with `errors.Is`. Use `errors.As` for typed details. Avoid classifying errors by matching text. A short action phrase is enough when the caller only needs diagnostic context.

## Wrap at meaningful transitions

Describe what this layer attempted. Omit repeated failure prefixes and let the underlying cause describe the problem. Include a safe identifier only when it helps diagnosis and the caller lacks it. Return the original error unchanged through pass-through functions.

```go
if err != nil {
    return fmt.Errorf("load container inventory: %w", err)
}
```

If both a classification and the original cause belong to the contract, wrap both. For example, a transport adapter may expose an unavailable condition and preserve a timeout for retry decisions.

```go
return fmt.Errorf("%w: dial engine: %w", ErrUnreachable, err)
```

Multiple `%w` verbs expose every operand to `errors.Is` and `errors.As`. Test the intended matches, including cancellation and deadlines. Avoid relying on `errors.Unwrap` to traverse a multi-error tree.

## Translate private vendor errors

The driven adapter owns SDK, database and driver classifications. Map them to project errors before returning. For example, a repository that promises a project-level missing-record condition can use this branch.

```go
if errors.Is(err, sql.ErrNoRows) {
    return fmt.Errorf("look up record %s: %w", recordID, ErrNotFound)
}
```

Handle unknown vendor failures with a project error carrying safe diagnostic details such as an operation and a sanitized status code. Preserve intended standard causes such as `context.Canceled` separately. Wrapping a private driver error with `%w` exposes its identity. Formatting it with `%v` still copies its text. Check both the error tree and rendered text. Keep vendor imports and classifications inside the adapter.

## Log once at the owning boundary

Handlers own request failures. HTTP response writers own render and write failures. The composition root owns startup failures and work it starts. Return asynchronous results to the initiating boundary so it can observe completion after the request ends. Map expected refusals to safe responses. Log unexpected failures once and keep technical causes out of HTML, headers and notifications.

```go
h.log.Error().Ctx(r.Context()).
    Err(err).
    Str("container_id", id).
    Msg("Docker container lookup failed")
```

Use a fixed event message. Avoid `.Msg(err.Error())`. Use snake_case keys and omit credentials, personal data and sensitive payloads, including in wrapped error text.

Attach known fields once at the boundary with `h.log.With().Str("container_id", id).Logger()` when several events share them. A logger attached with `WithContext` is visible to downstream functions receiving the derived context. It cannot update the original caller’s context. Keep zerolog out of inner layers. Return a typed error or result for safe fields discovered deeper in the call chain. Extract them at the boundary and avoid mutating a shared logger.

## Trace when instrumentation exists

When a function owns a span, record the final safe wrapped error once on that span before returning it. Follow the tracing library’s status conventions. Avoid adding a logger, another log event or a tracing dependency solely for this purpose.

## Further reading

- [Uber Go Style Guide on error wrapping](https://github.com/uber-go/guide/blob/master/style.md#error-wrapping)
- [10 Go error handling commandments](https://preslav.me/2026/05/19/10-golang-error-handling-commandments/)
- [Go guidance on choosing whether to wrap](https://go.dev/blog/go1.13-errors#whether-to-wrap)
