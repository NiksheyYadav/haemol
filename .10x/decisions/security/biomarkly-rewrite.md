# Security: threat model, biomarkly-rewrite (PROPOSED)
| Threat | Old code | Control |
|---|---|---|
| Read/edit/delete another person's report (IDOR) | present on every route; `user_id` null | owner on every row/query, 404 on mismatch, cross-account tests, route-list test (ADR-004) |
| Path traversal via upload filename | `target / file_name` | never use client filename in a path; store as random key |
| Open CORS | `*` | same-origin only |
| Signed file links not tied to owner | token holds path only | links issued after owner check, minutes of life |
| Third-party analytics on health data | PostHog | removed |
| Static admin token on /metrics | single bearer | no public metrics; internal only |
| Malicious PDF (bomb, parser bugs) | none | size/page caps, timeouts, child process, no JS, non-root container |
| Prompt injection from PDF text | n/a | models never see raw text in explain step; reader output is strict JSON and re-validated |
| PII to models/logs | n/a | mask header identifiers; logs carry no values |
| Cost abuse (credit burn) | n/a | auth required, per-day caps, budget alert |
| Data retention | S3 forever | retention setting, hard delete incl. files |
| Open sign-up (Q1: anyone with Google) | n/a | global + per-account caps, sign-up rate limit, kill switch, 7-day default retention, no admin viewer, privacy notice (spec 7b) |
Secrets: Container Apps secrets / managed identity; owner creates keys. No keys in git (`.gitignore` covers .env, *.gguf, samples/private).
Privacy law note: health data; India DPDP Act applies to real users; consent, purpose notice, deletion are in scope for any public launch. Not legal advice; review before public launch.

## Build review 2026-12-29
Done: owner in every SQL statement (store package), 404 on mismatch, isolation tests + mutation check, argon2id passwords, session tokens stored hashed, custom-header CSRF defence + SameSite=Lax, strict CSP (scripts only from self), no third-party scripts or analytics, upload type sniffed from bytes, filenames never used as paths, size and page caps, rate limits (sign-up per IP, login per IP, API per account), last X-Forwarded-For entry used for limits, logs carry no values.
Open: no email verification (spam is capped, not prevented); Postgres allows "Azure services" with TLS and a random password (ADR-006 #7); ACR admin credentials; PDF parsing runs in the app process (a crafted PDF could crash a read; recovered by panic handler, but not sandboxed); no account lockout beyond IP limits; privacy notice is not lawyer-reviewed; Document Intelligence sends uploaded scans to Azure inside the same subscription.
