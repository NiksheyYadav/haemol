# DevOps: biomarkly-rewrite (2026-12-29)
Written and NOT run: `deploy/deploy.sh` (region check, resource group, container registry, cloud image build, Postgres B1ms, Document Intelligence S0, log workspace capped 0.1 GB/day, Container Apps env + app with 1 replica), `deploy/killswitch.sh`, `deploy/teardown.sh`. `go run ./cmd/smoke <url> testdata/synth [-caps]` runs the safety checks against a live address.
Blocked: Azure CLI is not installed and nobody is signed in. Owner steps: `winget install Microsoft.AzureCLI`, `az login`, accept Document Intelligence terms if asked, then `bash deploy/deploy.sh`.
Not in the script: budget alert (do in portal), spending limit (keep ON, cannot be set by script), custom domain (not touched; Azure address only).
