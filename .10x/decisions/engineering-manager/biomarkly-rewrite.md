# Engineering Manager: biomarkly-rewrite (PROPOSED plan, not started)
Spikes first (each < half a day): S1 native boxes, S2 Document Intelligence, S3 CPU model, S4 region/price/quota.
Milestones (each ends with tests and a state update):
- M1 skeleton: repo, config, health, migrations, auth + owner-scoped store + cross-account test.
- M2 reading core: pdftext, table, catalog (start 60 tests), match, consistency; synthetic test set + scoreboard (old 2/14 = entry #0).
- M3 Azure reading: docintel client, caps, upload flow, jobs.
- M4 confirm screen + page highlight + medical view + CSV/FHIR.
- M5 patient view with templates; optional writer/reader if S3 passed.
- M6 deploy to Azure (needs owner OK), uptime check, runbook, your own report run, week-long live.
Order of risk: S1 > S3 > catalog size. No code before approval.
