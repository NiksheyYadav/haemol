# Handoff
Everything runs locally: `go run ./cmd/devserve` then http://localhost:8080. Tests: `go test ./...`.
To go live: owner signs in to Azure, then `bash deploy/deploy.sh`; then run `cmd/smoke` against the printed address; only then share the link. If the smoke test fails any check, run `bash deploy/killswitch.sh signups-off` and fix before opening it.
First thing to do with real data: put the owner's own report in `samples/private/` (git-ignored), run `go run ./cmd/dump <file>` to see what the reader finds, and fix the reader against it.
