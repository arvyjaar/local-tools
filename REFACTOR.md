# Local Tools refactoring

- [x] 1. Reject invalid S3 protection changes.
- [x] 2. Prevent stale statistics from repopulating the S3 cache.
- [x] 3. Buffer HTML rendering and report refresh failures safely.
- [x] 4. Separate S3 handlers by responsibility.
- [x] 5. Remove service calls from S3 templates.
- [x] 6. Prepare S3 views before rendering.
- [x] 7. Move Docker cleanup presentation into the web adapter.
- [x] 8. Select Docker pages and prepare display values in Go.
- [x] 9. Isolate Docker operations from unrelated resource failures.
- [x] 10. Add browser regression coverage with disposable data.
- [x] 11. Scope table state and separate browser components.
- [x] 12. Prevent stale requests from changing the current view.
- [x] 13. Enforce architecture boundaries and run the complete suite.

## Application services

- [x] 14. Split Docker inventory, container actions, removal, cleanup, usage and machine control into services with explicit dependencies.
- [x] 15. Split S3 browsing, protection, folders, files, deletion and statistics while preserving shared protection rules and cache invalidation.
- [x] 16. Wire each tool's Application into its web adapter and update tests for service ownership and shared state.
- [x] 17. Document the constructor and adapter conventions in the README and architecture skill.
- [x] 18. Verify imports, behavior and concurrency with the full suite, race detector and static checks.
