# Architect: biomarkly-rewrite (PROPOSED)
Diagram and package list: spec section 4. Reading pipeline: section 5. ADR-001, 002, 003, 005.
**Failure modes:** model down -> templates only; Document Intelligence cap hit -> native results + message; poppler fails/timeouts -> send pages to Document Intelligence; Postgres down -> readyz fails, UI shows retry; deploy -> single replica blips.
**Boundary rule:** `internal/match` and `internal/table` are pure (no network, no DB). Everything that touches the world is behind an interface.
