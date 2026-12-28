# SRE: biomarkly-rewrite (2026-12-29)
Signals present: `/healthz`, `/readyz`, JSON request logs without values or ids, daily cap counters in Postgres (`usage_daily`). Missing: external uptime check, alerts (set a budget alert and an uptime monitor after deploy). Runbook: `.10x/RUNBOOK.md`. Single replica: a deploy causes a short blip.
