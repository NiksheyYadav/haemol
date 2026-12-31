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

## 2026-12-30 landing page rebuild (user: "Fix it then, build it", after critique + design-system audit)
- Reason: first landing page was a bare headline, three grey boxes and a form; it told the product's one idea and never showed it.
- New home page (internal/web/static): hero with Create account / Sign in above the fold, a live made-up sample report (click a value, a box moves to where it was read; plain-words and doctor-table views), four proof rows (accuracy count read live from /accuracy.json with its caveat), steps, sign-up form. No external fonts or requests; respects reduced motion.
- Design system fixes from the audit: tokens in :root (colour, type scale, spacing, radius, shadow); hardcoded hex replaced with variables; :focus-visible; reduced-motion rule; checkbox 22px; one alert pattern (.msg / .urgent); renamed .top->.site-header, .top2->.obs-head, .grid4->.edit-fields; removed inline styles (.row.mt, .scroll-x).
- Accessibility fix: report list rows, report-page value cards and result rows are now keyboard reachable (press() helper: Enter/Space).
- Checked locally: desktop and 390px-wide frame, both views, keyboard on all four row types, report upload+confirm with a synthetic report, no console errors, go vet + go test ./... pass. Test account deleted; local servers stopped.
- NOT deployed. The live site still shows the old page until the user approves a redeploy (ko build + update Container App).
- Superdesign (hosted tool) login was started then stopped (low memory); user is not signed in there; nothing uploaded to it.

## 2026-12-30 Redesign: tubes + marked-up report + range (local only, not deployed)
- User picked all three mockups combined. Tubes = value against the lab's range; marker and red pen = where it was read; blue/yellow/coral = below/inside/above.
- Fonts: Big Shoulders, Work Sans, Red Hat Mono, Nothing You Could Do (OFL, subset from local files, licences shipped). Portfolio fonts removed.
- Fixed: range numbers now sit on the zone edges; bars use exact server numbers (num/low/high added to the patient view), so comma formats are safe; review screen no longer claims "all checked" at the start.
- Checked: go vet, go test ./..., smoke with caps on localhost, desktop and 390 px. Not checked: real phone, real scan, screen reader.

## 2026-12-30 New design LIVE on https://biomarkly.nikshey.xyz (user approved)
- Image biomarkly:20261230201848, revision 0000012. Roll back: `az containerapp update -n biomarkly -g rg-biomarkly --image bmacrpxv375.azurecr.io/biomarkly:20261230103605`.
- Smoke with caps passed on the domain. Looked at in Chrome.
- First live OCR test: a clean PNG of synth-D gave 14 of 14 numbers right. TSH unit "uIU/mL" was read as "ulU/mL", so its range was dropped and the row was marked doubtful. To do: treat ulU as uIU in units.

## 2026-12-30: motion (local commit 82cc8d2, NOT live yet, waiting for the user's yes)
- `internal/web/static/motion.js`: liquid engine (tubes, spill, wave, range edges), gliding marker, pen writing, pinned page-to-tube scene.
- Rules: real results never overshoot (levels checked exact), loop sleeps when idle, ripples hold still while the page scrolls, reduced motion shows the final state.
- In the pinned scene use `Slide` (transform only). Repainting canvases there while scrolling stuttered badly on the user's laptop.
- Checked: go vet, go test, local smoke with caps, 390 px frames (before the Slide change), reduced motion. Fast repeated scrolling still shows a few pauses here (old page 3-5, new 7 on a longer page).

## 2026-12-31: motion design and long reports are LIVE
- Live image `biomarkly:20261231143504` (revision 14). Previous: `20261231142024` (motion only), `20261230201848` (still design).
- Limits: 60 pages a report, 20 MB, 200 scanned pages a day for the whole site (setting GLOBAL_OCR_PAGES_PER_DAY).
- Reader: opens nested form blocks (`internal/pdftext/content.go`), own ToUnicode table, unreadable pages go to OCR. Rows: `internal/words/words.go`.
- Checked live: a real 20-page lab report, a 40-page made-up scan (23 of 23), full smoke with caps.
- Not read: word results ("Negative") and spans ("1-2"); they are listed for the user on the check screen.
- Not tested: messy phone photos.

## 2026-12-31 test guide for India (NOT live, NOT pushed)
- 212 tests explained; reasons + tips on out-of-range results; About button per result; "What stands out" list; public searchable page #/tests (GET /api/tests); word results are now real results.
- Checked: all Go tests; 57 numbers of the owner's report and 92 synthetic values unchanged; 18 word results now read; 75 of 75 results have an entry; forced checks on that report 14 -> 4; browser at desktop and 375 px; smoke test on the local copy.
- Not checked: no doctor has reviewed the text; real phone; Document Intelligence with word results on a scan.
- Phone header: menu goes on its own line under 500 px.
- Next: owner's yes for live; separate yes for push.
- Final review fixes: a word result gets a verdict only when both sides are clear ("Pending" or "Not done" is never a finding); blood smear rows have their own entry; unusual or scanned word results and scanned guide-only tests must be checked by the user; urine names are marked "(urine)".
- Release check must also upload an image-only copy of testdata/forms/forms-4-pages.pdf, because word results have not been read through Document Intelligence yet.

## 2026-12-31 test guide LIVE (owner said "Ok" to live + push)
- Image biomarkly:20261231155223, revision biomarkly--0000015. Rollback: `az containerapp update -n biomarkly -g rg-biomarkly --image bmacrpxv375.azurecr.io/biomarkly:20261231143504`.
- Live checks: files equal local, 212 guide tests, smoke 33 of 33, picture-only copy of forms-4-pages.pdf 12 of 12 right (word results through Document Intelligence work; they ask for a check, as designed).
