#!/usr/bin/env bash
# Deletes EVERYTHING Biomarkly created on Azure (the whole resource group), including all stored reports.
set -euo pipefail
RG="rg-${BM_NAME:-biomarkly}"
read -r -p "Delete resource group $RG and everything in it? Type yes: " a
[ "$a" = yes ] && az group delete -n "$RG" --yes --no-wait && echo "Deleting..."
