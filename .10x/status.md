# Status
- Phase: **Built and tested locally. NOT deployed. Blocked on the owner's Azure sign-in.**
- Owner instruction 2026-12-29: complete and deployed end to end by morning, use 10x.
- Done: spec + ADR-001..006 + role decisions; reader, store, server, web page; tests (see decisions/qa); deploy scripts; accuracy scoreboard; runbook.
- Not done: Azure resources (no CLI, no sign-in), live URL, smoke test on live app, Google sign-in, language-model reader/writer, Blob, real-report test, budget alert, uptime check, April tag on haemol (needs push, owner's call).
- Next step for the owner: `winget install Microsoft.AzureCLI`, `az login`, `bash deploy/deploy.sh`, then `go run ./cmd/smoke https://<address> testdata/synth`.


## 2026-12-30 deploy result
- Azure (rg-biomarkly, region eastasia): ACR, Postgres B1ms, Document Intelligence S0, Container Apps env + app. Image built with ko (ACR Tasks is blocked on free subscriptions).
- Live smoke test against the Azure address: ALL CHECKS PASSED (sign-up, upload, 14 of 14 values, isolation 404s, delete, upload cap).
- Open sign-in is ON. Not tested live: real Document Intelligence on a scan, a real blood report.
- Fixes: deploy.sh db create flag, ko build, reuse resource group. Known script gap: smoke test can start before the reopened revision takes traffic.

## 2026-12-30 domain switch (user approved: "Yes, move the domain")
- DNS (Netlify zone nikshey.xyz): added TXT asuid.biomarkly (Azure verification), replaced CNAME biomarkly -> cname.vercel-dns.com (TTL 3600) with CNAME biomarkly -> biomarkly.orangeglacier-b5307fb3.eastasia.azurecontainerapps.io (TTL 300). No other records touched.
- Azure: hostname added + managed certificate bound (SniEnabled). First bind failed on a local network blip; retry worked.
- Verified on https://biomarkly.nikshey.xyz: valid cert (GeoTrust/DigiCert, to 2027-06-30), /readyz 200, /accuracy.json 200, full smoke ALL CHECKS PASSED (sign-up, isolation, 14/14 values, delete).
- Rollback: see deploy/.dns-original.txt (delete both new records, recreate old CNAME).
- NOT done: push/merge/tag (not approved). Real DI scan test, user's own report, no LLM deployed.
