# Staff Engineer: biomarkly-rewrite (PROPOSED)
Greenfield. Conventions: Go standard layout (`cmd/`, `internal/`), `slog` JSON logs with no health values, errors wrapped with context, table-driven tests, `govulncheck` and `go vet` in CI, one SQL migration folder, data files (catalog) in versioned JSON/YAML with a validator test, no global state, config from env, graceful shutdown, request ids.
**Review rule:** any new route must go through the owner-checked wrapper; a test enumerates routes.
