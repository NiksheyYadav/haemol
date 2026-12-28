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
