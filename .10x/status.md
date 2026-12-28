# Status
- Phase: **Built and tested locally. NOT deployed. Blocked on the owner's Azure sign-in.**
- Owner instruction 2026-12-29: complete and deployed end to end by morning, use 10x.
- Done: spec + ADR-001..006 + role decisions; reader, store, server, web page; tests (see decisions/qa); deploy scripts; accuracy scoreboard; runbook.
- Not done: Azure resources (no CLI, no sign-in), live URL, smoke test on live app, Google sign-in, language-model reader/writer, Blob, real-report test, budget alert, uptime check, April tag on haemol (needs push, owner's call).
- Next step for the owner: `winget install Microsoft.AzureCLI`, `az login`, `bash deploy/deploy.sh`, then `go run ./cmd/smoke https://<address> testdata/synth`.
