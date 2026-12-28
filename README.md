# Biomarkly (rewrite)

A blood report you can check. Upload a lab report; every value is linked to its place on the page, uses the range printed by your own lab, and is explained only after you confirm it. Two views: plain words for patients, a clean table for doctors. No disease prediction. Not a medical device.

## Run it on this computer
    go run ./cmd/devserve          # starts a local Postgres (about 50 MB, once) and the app at http://localhost:8080
    go run ./cmd/smoke http://localhost:8080 testdata/synth     # safety checks against the running app

## Tests
    go test ./...                  # the server tests start their own throwaway Postgres
    go run ./cmd/eval              # scores the reader on the public synthetic set, writes internal/web/static/accuracy.json

## Put it on Azure (you sign in, the script does the rest)
    winget install Microsoft.AzureCLI
    az login
    bash deploy/deploy.sh
    go run ./cmd/smoke https://<address printed by the script> testdata/synth

Kill switches: `bash deploy/killswitch.sh signups-off` (also `readonly-on`). Remove everything: `bash deploy/teardown.sh`.

## Layout
    cmd/biomarkly   the server          internal/words    table rows from positioned words
    cmd/eval        accuracy scoring    internal/match    names, units, ranges, flags, checks
    cmd/smoke       live safety checks  internal/catalog  the list of tests and plain text
    internal/store  all SQL, owner-scoped   internal/web  routes and the web page
    internal/pdftext, docintel  readers     internal/explain  the two views
    testdata/synth  invented reports + answers (public)    samples/private  YOUR real reports (git-ignored)
    legacy-haemol/  the old code, read-only (git-ignored)

Design and decisions: `.10x/specs`, `.10x/adrs`.
