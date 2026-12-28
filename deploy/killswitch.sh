#!/usr/bin/env bash
# Usage: bash deploy/killswitch.sh signups-off | signups-on | readonly-on | readonly-off
set -euo pipefail
RG="rg-${BM_NAME:-biomarkly}"; APP="${BM_NAME:-biomarkly}"
case "${1:-}" in
  signups-off) v="SIGNUPS_DISABLED=true";; signups-on) v="SIGNUPS_DISABLED=false";;
  readonly-on) v="READ_ONLY=true";; readonly-off) v="READ_ONLY=false";;
  *) echo "usage: $0 signups-off|signups-on|readonly-on|readonly-off"; exit 1;;
esac
az containerapp update -n "$APP" -g "$RG" --set-env-vars "$v" -o none && echo "done: $v"
