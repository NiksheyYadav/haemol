# Runbook (week-1 live)
| Symptom | Do this |
|---|---|
| Site down | `az containerapp logs show -n biomarkly -g rg-biomarkly --tail 100`. `/healthz` = process up, `/readyz` = database reachable. Roll back: `az containerapp revision list -n biomarkly -g rg-biomarkly` then `az containerapp ingress traffic set ... --revision-weight <old>=100`. |
| Credit nearly used | Run `bash deploy/killswitch.sh readonly-on`, check Cost Management, lower caps in the deploy script variables and redeploy. |
| Strangers abusing sign-up | `bash deploy/killswitch.sh signups-off`. |
| Reports read wrongly | Users fix values on the confirm screen. Add the layout to `testdata/synth` and fix the reader, then re-run `go run ./cmd/eval`. |
| Someone asks to delete their data | They can do it themselves (Delete my account). Reports also auto-delete after RETENTION_DAYS (7). |
| Scans do not read | Check `DOCINTEL_ENDPOINT` and key are set (`/api/config` shows `ocr:true`) and the daily OCR page cap was not hit. |
| End of week 1 | `bash deploy/teardown.sh` removes everything, or upgrade the subscription if you want to keep it. The $200 credit ends after 30 days. |
