# SRE: biomarkly-rewrite (PROPOSED)
SLOs for the live week: `/healthz` up 99% (api min 1 replica); upload-to-values (native PDF) p95 under 20 s; scans under 90 s; model never blocks the confirm screen.
Signals: request id on every log line; counters for jobs, cap hits, Document Intelligence calls, model timeouts; no health values in logs. One external uptime check. Runbook: api down, Postgres down, model slow, Document Intelligence quota/cap hit, credit low (budget alert at set levels), how to delete all data.
