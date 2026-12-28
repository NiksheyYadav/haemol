# Biomarkly rewrite: design (v0.1, PROPOSED, not approved)

Date: 2026-12-28 (written overnight). Status: design only. No app code exists or will be written until you approve this.
Old code: `NiksheyYadav/haemol` (cloned read-only to `legacy-haemol/`, ignored by git). Everything is rewritten. Nothing is copied.

## 1. What we are building

A web app. You upload a blood report (PDF, scan or photo). Biomarkly reads every value, shows you each one next to the place it came from on the page, and you confirm them. Only then does it explain the report, in two views:

- **Medical view (for doctors):** dense table. Lab's own reference range, flag, distance from the limit, page link, source and confidence, trend if there are earlier reports. Export as CSV and FHIR.
- **Patient view (for normal people):** plain words, grouped by body area, calm tone, "questions to ask your doctor".

Not in the product: disease prediction, diagnosis, risk scores, "conditions". The word "medical grade" is never used.

### The reason to use it instead of ChatGPT or Claude

"A report you can check." Three things a chat window does not give you:

1. **Every value is linked to where it is on the page.** Click a value, the page opens with a box on it.
2. **The lab's own reference range, not a generic one.** We read the range printed next to the value. A fixed table is used only as a labelled fallback ("not from your lab").
3. **A public accuracy test.** A test set and score table anyone can re-run. We publish the score, including where we lose.

Plus two supporting checks: self-consistency checks (for example MCH = Hb / RBC x 10, differential % adds to 100, LDL by Friedewald) that catch misreads, and the confirm step, so the explanation is built only on values you approved.

Honest risk: a good chat model may read reports as well as we do. If the public test shows that, the value is the checking experience (links, lab ranges, consistency, confirm step), and we say so. We never claim "more accurate" unless the test proves it.

## 2. What the old version taught us (from reading the code)

| Finding | Evidence in old code | What the rewrite does |
|---|---|---|
| Backend is dead | `biomarkly.vercel.app` returns 200, `/api/backend/health` returns 502 `DNS_HOSTNAME_NOT_FOUND` (checked 2026-12-28). The web app proxies to `API_SERVER_URL`, which no longer resolves. | New hosting on Azure. Old site stays up as is. |
| 2 of 14 values right | `pipeline/extract.py`: regex over flattened text (`name: number`), first match wins, patterns like `alt`, `ast`, `hb` have no word boundary, no table or column logic, units are guessed. A spaCy "number" fallback guesses names from the 48 characters before a number. | Real table reading with coordinates (section 5). |
| Wrong ranges | `_build_param(..., "male", 30)` always computes ranges for a 30-year-old male from a fixed table. The range printed on the report is never read. | Read the lab's range from the page. Fixed table = labelled fallback only. |
| No owner checks | `GET/PATCH/DELETE /reports/{id}`, `POST /reports/{id}/analyze`, `GET /analyses/{id}`, audio and feedback routes all take an id and nothing else. `Report.user_id` is nullable and never set. Anyone with an id can read, edit or delete. | Section 7. Owner on every row, every query. |
| Other hazards | CORS `allow_origins=["*"]`; upload filename used in a path (`target / file_name`) without cleaning; `create_all` at import; PostHog telemetry; `/metrics` guarded by one static token. | Removed or redone. No third-party analytics. |
| Disease prediction | `hemalens_v3_models/` and `apps/api/model_artifacts/*.pkl` (anemia, diabetes, kidney, liver, thyroid; sklearn, xgboost, lightgbm). | Deleted from the design completely. Not switched off: gone. |

## 3. Scope

**Week-1 live build (MVP):** sign-in, upload, extraction, confirm screen with page links, medical view, patient view (English), delete my data, public accuracy page, on Azure for at least one week with your own report.

**Not in week 1 (YAGNI):** Hindi, audio, trends across reports, mobile app, payments, doctor accounts or sharing, custom domain, multi-region. Hindi and trends are the first things to add after.

**Non-goals forever:** diagnosis, prediction, treatment advice, calling it medical grade.

## 4. Architecture

One Go service plus one optional model service. Small on purpose.

```
 Browser (static UI, served by the Go service)
    |
    v
 [api]  Go, Azure Container App (external HTTPS)
    |-- Postgres Flexible Server  (reports, values, owners, audit)
    |-- Blob Storage, private     (uploads, page images)
    |-- Document Intelligence S0  (tables + OCR, only when needed)
    |-- [llm]  llama.cpp server, Container App (internal only, scale to zero)
```

- **api** is a single Go binary: HTTP API, background worker (a Postgres job table, no Redis, no Celery), and the embedded static front end. One replica to start (keeps rate limits and jobs simple).
- **llm** is a separate container so it can scale to zero and so the app works with it turned off.
- Region and sizes: see section 11 (unverified).
- PDF text and positions: `pdftotext -bbox-layout` (poppler) and `pdftoppm` for page images, run as a child process inside the api container with timeouts. No cgo, no AGPL library linked in. Spike S1 decides this for real.

### Components (each one thing, testable alone)

| Package | Job | Depends on |
|---|---|---|
| `internal/ingest` | upload checks, file type, page count, hash | storage |
| `internal/pdftext` | words + boxes from native PDFs | poppler |
| `internal/docintel` | calls Document Intelligence Layout/Read, maps polygons to boxes | Azure |
| `internal/table` | rows and columns from boxes (header detection, row grouping) | none (pure) |
| `internal/match` | test-name -> code, unit normalising, range parser, flag logic, consistency checks | catalog data |
| `internal/catalog` | the curated list of tests: names, aliases, LOINC code, units, conversions, plausible limits, fallback ranges, patient text | data files |
| `internal/vlm` | optional second reader (image -> candidate rows as strict JSON) | llm |
| `internal/explain` | builds both views from confirmed values | catalog, llm (optional) |
| `internal/store` | all SQL. Every function takes `ownerID` | Postgres |
| `internal/auth` | sign-in, sessions | |
| `internal/web` | routes, middleware | all |

## 5. Reading the report (your 5 steps, made concrete)

Every value we keep is an **Observation** with: raw test name, canonical test (LOINC), value, unit, lab range (raw text + parsed low/high/bands), lab flag as printed, **page + box**, **source** (`native`, `docintel`, `vlm`, `user`), confidence, and consistency results.

1. **Native text first.** If the PDF has its own text (most lab PDFs do), take words with positions from it. No Azure call, no cost. If a page has almost no text, treat it as a scan.
2. **Document Intelligence for tables, scans and photos.** Layout model for tables and positions, Read for OCR. The free tier reads only the first 2 pages (and 4 MB), so **S0 is the plan**. Pages are counted and capped (section 8).
3. **Go matches** names, units and ranges. Pure code, fully unit-tested:
   - table rows from boxes: find the header row (Test / Result / Unit / Reference), group words into rows by y, assign columns by x;
   - name -> canonical test through the catalog (aliases, typos, "S. Creatinine", "SGPT (ALT)");
   - units: normalise (`10^3/uL`, `thou/mm3`, `Lakh/cumm`), convert only when the catalog says how;
   - ranges: `13.0 - 17.0`, `< 200`, `> 40`, `Up to 5.6`, banded text (`Desirable < 200 / Borderline 200-239 / High >= 240`), sex-specific lines;
   - flag: we compute our own flag from the lab range and compare with the lab's printed flag. If they disagree, we show the disagreement, never hide it;
   - consistency checks: MCH, MCHC, Hct vs Hb, differential sums, A/G ratio, LDL, total vs direct bilirubin, plausibility limits per test.
4. **Light model as optional second reader.** On a page where Go is unsure or consistency fails, the model reads the page image and proposes rows as strict JSON. Its rows are **candidates**: they must pass the same Go matcher and checks, and they are marked `source=vlm`. If the model is off, slow or wrong, nothing breaks. It never invents a value that is not on the page (we verify the value text exists in the page words or OCR).
5. **You confirm before any explanation.** Confirm screen: page image with the box on the left, editable row on the right. "Confirm all that agree with the page" for the easy ones, forced review for low-confidence and failed-check ones. Edited values are marked `user`. The explanation step refuses to run until every value is confirmed or deleted, and it stores a hash of the confirmed set, so any later edit invalidates the old explanation.

**If native positions turn out too hard to get in Go (spike S1):** fallback is to send every page to Document Intelligence and use native text only as a cross-check. More cost, same design.

## 6. The light model: what it may and may not do

PaddleOCR-VL (0.9B) is a **reading** model. It cannot write patient explanations. So we split the jobs. Two options:

- **A. (recommended)** Explanations come from **fixed, reviewed templates** in the catalog, filled with the confirmed values and ranges. A small text model is optional and may only **reword** a template for reading level. A checker rejects its output if it contains any number or test name that is not in the confirmed set, and we fall back to the template text. The patient view is complete with the model off.
- **B.** Two models (reader + a small writer), writer free to compose. More fluent, harder to trust, harder to test. Not recommended for a product whose promise is "you can check it".

Rules for any model call: never send the patient's name, date of birth, lab id or address (we mask header text first); the model gets confirmed structured values only (explain step) or a page image (reader step); output must be strict JSON or checked text; every call has a timeout; the app never waits on the model to stay usable.

Which writer model, and whether PaddleOCR-VL is usable on CPU at all, is decided by spike S3 on Azure, not on your laptop. Nothing is downloaded tonight.

## 7. Who can see what (fixing the ownership bug)

- Every table row has a **non-null `owner_id`**. The `store` package has no "get by id" function: every function takes `ownerID` and filters `WHERE id = $1 AND owner_id = $2`. A wrong owner gets **404**, same as missing.
- ids are random 128-bit values, never counters.
- Uploaded files and page images are in a private container. The browser gets a **short-lived signed link** (a few minutes) issued only after the owner check, or the api streams them.
- Sign-in (Q1, updated 2026-12-28): **open Google sign-in. Any Google account can sign in. No email allowlist, no invite codes.** (Your words to the other session were "Sign in hone de all"; I read that as "let everyone sign in". Tell me if you meant something else.) You create the Google OAuth client (it is a key, so yours). What open sign-in changes is in section 7b.
- Sessions: secure, HttpOnly, SameSite cookie; CSRF token on writes; CORS closed (same origin only).
- Required tests (they block release): a second account tries every route with the first account's ids, and must get 404 on all of them, and the route list is checked by a test so a new route cannot skip the owner check.
- Delete my data: removes rows, files and page images, and writes an audit line with no health values.

## 7b. What open sign-in changes

Anyone with a Google account can create an account. The code already treats every account as a stranger (section 7), but cost, abuse and responsibility change:

**Cost and abuse**
- Every upload can spend Document Intelligence money and CPU. Google accounts are cheap to make, so per-account caps alone are not enough. We add **global caps**: pages per day to Document Intelligence across all accounts, uploads per day, new accounts per hour. When a global cap is hit the app says "busy, try tomorrow" and still reads native-text PDFs, so nobody can burn the credit. The spending limit stays on as the last wall.
- Per-account caps (suggested, you set them): 3 uploads a day, 12 pages a report, 10 MB a file.
- Rate limits per IP and per account on sign-in, upload and API (one replica, or counters in Postgres).
- A **kill switch**: one setting stops new sign-ups, or makes the app read-only, with no redeploy.
- Models stay optional and are skipped first under load.
- Strangers upload hostile files: size and page caps, timeouts, no scripts, non-root container.

**Other people's report data (the big change)**
- Until now the only real report was yours. With open sign-in the app holds health data of people you do not know. The owner checks (section 7) and cross-account tests become the main protection and are a **release gate**.
- Defaults for strangers: **short retention** (reports and files auto-delete after 7 days unless the user keeps them), one-click "delete everything", no analytics, no values in logs, and no admin viewer, so nobody (including you) can read other people's reports.
- A short **privacy notice and terms page** before the first upload: consent, which Azure services see the file, how to delete. Adults only.
- If real strangers use it, India's DPDP Act 2023 applies to you as the one running it (notice, consent, deletion, breach handling). This is not legal advice; get it reviewed before any public launch.
- The "not a medical device" text and the rule-based urgent value notice matter more with strangers.

**My suggestion (you decide):** keep sign-in open, but run the live week as a soft launch: do not advertise it, keep the global caps low, watch the numbers, and widen only after week 1. Going live still needs your yes.

## 8. Cost, limits and the credit

- The $200 Azure free-account credit **expires after 30 days**. One week fits. After day 30 the subscription is disabled unless you upgrade. We plan to tear down or upgrade by then.
- **Keep the spending limit on.** When credit runs out everything is disabled. So we add: a budget alert, and **our own daily caps**: pages sent to Document Intelligence per day, uploads per account per day, max pages per report (default 12), max file size 10 MB. When a cap is hit the app says so and still shows native-text results.
- Container Apps: scale to zero is possible; the free monthly grant is 180,000 vCPU-seconds, 360,000 GiB-seconds, 2 million requests. The api keeps 1 replica warm. The llm app starts from zero and is warmed when you start an upload; its load time must never block the confirm screen.
- Log Analytics gets a daily ingestion cap.
- With open sign-in the global caps in section 7b apply on top of these.
- Rough estimate for the week (to be checked in the Azure pricing calculator before we create anything): small. Postgres B1ms, a Basic container registry, Blob and the always-on api are the steady costs; Document Intelligence and the llm are per use. We expect well under the credit, and will show the number before you approve.

## 9. Testing and the public accuracy set

- **Public test set (in the repo):** synthetic reports we generate (PDF with native text, PDF as image, phone-photo-style) in the layouts of common Indian labs, with a ground-truth JSON for each. Plus de-identified real reports **only** from people who agree, with names and ids removed from the file and ground truth. **Your own report and its answers stay in `samples/private/`, which git ignores.**
- **First acceptance test:** the 14-value case where the old code got 2. Rebuild it as a synthetic report. Old result is entry #0 on the scoreboard.
- **Scores (per read path: native, docintel, vlm, final after confirm):** test matched, value exact, unit, range, flag, box overlap. Reported with counts ("112 of 120"), not only percentages. Published at `/accuracy`, generated by CI from a run anyone can repeat.
- Unit tests for table, range parser, units, consistency (property tests for the range parser), authz tests (section 7), contract tests with recorded Document Intelligence responses, a few end-to-end runs on the live Azure app.
- Language rule for all text: "not a medical device; not diagnostic; talk to your doctor". A rule-based **urgent value notice**: if the lab prints "critical" or a value passes a curated limit, the patient view says "contact a clinician soon", with no guessing.

## 10. Delivery

- Build images in the cloud (`az acr build`), so your laptop never needs Docker or big downloads.
- Spikes S1..S4 first (section 12). Then milestones M1..M6 (in `decisions/engineering-manager/`).
- **Old site:** tag the April version of `haemol` in git and leave the Vercel site as is. The tag is a push, so it waits for your yes (Q5).
- Rollback: Container Apps keeps revisions; traffic can go back to the last good one in one command.
- Monitoring: `/healthz` and `/readyz`, structured logs with **no health values in them**, one external uptime check, simple runbook.

## 11. Unverified, to settle in spikes (not facts yet)

| Item | What we know | How we settle it |
|---|---|---|
| Document Intelligence S0 price | Microsoft pricing page shows placeholder amounts in search. I recall about $1.50 per 1,000 pages (Read) and $10 per 1,000 pages (Layout) but have **not** verified. | Azure pricing calculator, before approval of resources. |
| Document Intelligence free F0 | Verified in Microsoft Q&A and docs: first 2 pages only, 4 MB, 500 pages a month. S0 reads up to 2,000 pages, 500 MB. | none |
| Region | Central India would be nearest to you. Whether Document Intelligence, Container Apps and Postgres all exist there, and whether your subscription may use it, is **not checked**. | `az` queries after you sign in (S0). |
| Container Apps size | Docs: Consumption-only environment max 2 vCPU / 4 GiB; consumption profile in a workload-profiles v2 environment 4 vCPU / 8 GiB. | Choose v2, confirm at create time. |
| PaddleOCR-VL in llama.cpp | Only third-party model cards, pointing to llama.cpp PR #18825. Speed on 2-4 vCPUs is **untested**. | Spike S3. If too slow, the second reader is dropped from week 1. The app does not need it. |
| Free Postgres | Free-account offers for Postgres exist but terms change. | Check in calculator. Otherwise B1ms paid from credit. |
| poppler word boxes in a container | Believed fine (`pdftotext -bbox-layout`). | Spike S1. |

## 12. Spikes (first work after approval, each under half a day)

- **S1** Native PDF words + boxes via poppler, on 3 sample PDFs. Pass: correct boxes for 95% of values. Fail: send all pages to Document Intelligence.
- **S2** Document Intelligence Layout on a 5-page scan and a phone photo (needs S0 resource and your key). Pass: tables with polygons.
- **S3** llama.cpp CPU on Azure: PaddleOCR-VL page read time, and one small writer model. Pass: under 60 seconds a page. Fail: drop reader/writer from week 1.
- **S4** Region and quota check, price check, estimate the week.

## 13. Open questions for you (answer when you review)

- **Q1 Sign-in: ANSWERED, open Google sign-in for everyone (my reading of your words; please confirm).** Follow-ups to set: caps, 7-day default retention, soft launch (section 7b).
- **Q2 Model split:** option A (templates + optional reword, recommended) or B.
- **Q3 Storage:** Azure Postgres + Blob (recommended). Alternative: one SQLite file on Azure Files, fewer parts but file locking risk.
- **Q4 Region:** Central India if available, else nearest allowed (we check first).
- **Q5 April tag:** tag `haemol` at its last April commit (`77fd130`, 2026-04-12) now or after launch. Needs your push approval either way.
- **Q6 Which credit:** Azure free account ($200, 30 days) or something else (for example a student offer)?
- **Q7 Hindi:** after week 1, yes or no?

## 14. Things I will ask you before doing

Create any Azure resource, go live, move any domain, push or merge anything. Your part: Azure sign-in, terms, card, keys (Document Intelligence key if we use one, Google OAuth client, Postgres password).
