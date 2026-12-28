#!/usr/bin/env bash
# Creates everything Biomarkly needs on Azure and deploys it. Run from the repo root in Git Bash:
#   az login            (you do this: it opens a browser)
#   bash deploy/deploy.sh
# Safe to run again: it reuses what already exists. Nothing is created until you have signed in.
# Costs: see .10x/specs. The Azure spending limit on a free account is NOT changed by this script.
set -euo pipefail
cd "$(dirname "$0")/.."

NAME="${BM_NAME:-biomarkly}"
RG="rg-$NAME"
SUFFIX_FILE="deploy/.state"
mkdir -p deploy
[ -f "$SUFFIX_FILE" ] || echo "SUFFIX=$(LC_ALL=C tr -dc 'a-z0-9' </dev/urandom | head -c 6)" > "$SUFFIX_FILE"
# shellcheck disable=SC1090
source "$SUFFIX_FILE"
ACR="bmacr${SUFFIX}"; PG="bm-pg-${SUFFIX}"; DI="bm-di-${SUFFIX}"; ENVN="bm-env-${SUFFIX}"; APP="$NAME"; LAW="bm-logs-${SUFFIX}"
TAG="$(date +%Y%m%d%H%M%S)"

say() { printf '\n== %s\n' "$*"; }

command -v az >/dev/null || { echo "Azure CLI is not installed. Run: winget install Microsoft.AzureCLI"; exit 1; }
az account show >/dev/null 2>&1 || { echo "You are not signed in. Run: az login"; exit 1; }
SUB_NAME="$(az account show --query name -o tsv)"; SUB_ID="$(az account show --query id -o tsv)"
echo "Subscription: $SUB_NAME ($SUB_ID)"
echo "Offer type:   $(az account show --query 'subscriptionPolicies.quotaId' -o tsv 2>/dev/null || echo unknown)"
echo "Reminder: keep the spending limit ON (Azure portal > Subscriptions > your subscription > Overview)."

say "Registering providers (one time)"
for p in Microsoft.App Microsoft.OperationalInsights Microsoft.ContainerRegistry Microsoft.DBforPostgreSQL Microsoft.CognitiveServices; do
  az provider register --namespace "$p" --wait >/dev/null
done

say "Choosing a region where all four services exist"
norm() { echo "$1" | tr -d ' ' | tr 'A-Z' 'a-z'; }
has() { az provider show -n "$1" --query "resourceTypes[?resourceType=='$2'].locations[]" -o tsv | while read -r l; do [ "$(norm "$l")" = "$3" ] && echo yes; done | head -1; }
LOC=""
for cand in ${BM_REGION:-centralindia southindia southeastasia eastasia uaenorth westeurope northeurope eastus2 eastus}; do
  ok=1
  [ "$(has Microsoft.App managedEnvironments "$cand")" = yes ] || ok=0
  [ "$(has Microsoft.DBforPostgreSQL flexibleServers "$cand")" = yes ] || ok=0
  [ "$(has Microsoft.CognitiveServices accounts "$cand")" = yes ] || ok=0
  [ "$(has Microsoft.ContainerRegistry registries "$cand")" = yes ] || ok=0
  if [ $ok = 1 ]; then LOC="$cand"; break; fi
done
[ -n "$LOC" ] || { echo "No region has all services. Set BM_REGION and retry."; exit 1; }
echo "Region: $LOC"

say "Resource group"
az group create -n "$RG" -l "$LOC" -o none

say "Container registry (Basic)"
az acr show -n "$ACR" -g "$RG" >/dev/null 2>&1 || az acr create -n "$ACR" -g "$RG" -l "$LOC" --sku Basic --admin-enabled true -o none

say "Building the image in the cloud (nothing is built on this laptop)"
az acr build -r "$ACR" -t "biomarkly:$TAG" -t "biomarkly:latest" . -o none
IMAGE="$ACR.azurecr.io/biomarkly:$TAG"

say "Postgres flexible server (smallest burstable size)"
SECRETS=deploy/.secrets.env
[ -f "$SECRETS" ] || echo "PGPASS=$(LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 32)" > "$SECRETS"
# shellcheck disable=SC1090
source "$SECRETS"
if ! az postgres flexible-server show -n "$PG" -g "$RG" >/dev/null 2>&1; then
  az postgres flexible-server create -n "$PG" -g "$RG" -l "$LOC" --tier Burstable --sku-name Standard_B1ms --storage-size 32 --version 16 \
    --admin-user bmadmin --admin-password "$PGPASS" --public-access 0.0.0.0 --yes -o none
fi
az postgres flexible-server db create -g "$RG" -s "$PG" -d biomarkly -o none 2>/dev/null || true
DBURL="postgres://bmadmin:${PGPASS}@${PG}.postgres.database.azure.com:5432/biomarkly?sslmode=require"

say "Document Intelligence (S0, because the free tier reads only 2 pages)"
if ! az cognitiveservices account show -n "$DI" -g "$RG" >/dev/null 2>&1; then
  az cognitiveservices account create -n "$DI" -g "$RG" -l "$LOC" --kind FormRecognizer --sku S0 --custom-domain "$DI" --yes -o none \
   || { echo "If this failed on terms, open the Azure portal once, create a Document Intelligence resource by hand to accept the terms, delete it, and run this script again."; exit 1; }
fi
DI_ENDPOINT="$(az cognitiveservices account show -n "$DI" -g "$RG" --query properties.endpoint -o tsv)"
DI_KEY="$(az cognitiveservices account keys list -n "$DI" -g "$RG" --query key1 -o tsv)"

say "Container Apps environment (logs capped at 0.1 GB a day)"
az monitor log-analytics workspace show -g "$RG" -n "$LAW" >/dev/null 2>&1 || az monitor log-analytics workspace create -g "$RG" -n "$LAW" -l "$LOC" --quota 0.1 --retention-time 30 -o none
LAW_ID="$(az monitor log-analytics workspace show -g "$RG" -n "$LAW" --query customerId -o tsv)"
LAW_KEY="$(az monitor log-analytics workspace get-shared-keys -g "$RG" -n "$LAW" --query primarySharedKey -o tsv)"
az containerapp env show -n "$ENVN" -g "$RG" >/dev/null 2>&1 || az containerapp env create -n "$ENVN" -g "$RG" -l "$LOC" --logs-workspace-id "$LAW_ID" --logs-workspace-key "$LAW_KEY" -o none

say "Deploying the app (one replica, 0.5 vCPU, 1 GiB)"
ACR_USER="$(az acr credential show -n "$ACR" --query username -o tsv)"
ACR_PASS="$(az acr credential show -n "$ACR" --query 'passwords[0].value' -o tsv)"
LIMITS="MAX_UPLOADS_PER_DAY=${MAX_UPLOADS_PER_DAY:-5} GLOBAL_UPLOADS_PER_DAY=${GLOBAL_UPLOADS_PER_DAY:-60} GLOBAL_OCR_PAGES_PER_DAY=${GLOBAL_OCR_PAGES_PER_DAY:-40} GLOBAL_SIGNUPS_PER_DAY=${GLOBAL_SIGNUPS_PER_DAY:-40} SIGNUPS_PER_IP_HOUR=${SIGNUPS_PER_IP_HOUR:-5} RETENTION_DAYS=${RETENTION_DAYS:-7}"
if az containerapp show -n "$APP" -g "$RG" >/dev/null 2>&1; then
  az containerapp secret set -n "$APP" -g "$RG" --secrets "dburl=$DBURL" "dikey=$DI_KEY" "acrpass=$ACR_PASS" -o none
  az containerapp update -n "$APP" -g "$RG" --image "$IMAGE" -o none
else
  az containerapp create -n "$APP" -g "$RG" --environment "$ENVN" --image "$IMAGE" \
    --registry-server "$ACR.azurecr.io" --registry-username "$ACR_USER" --registry-password "$ACR_PASS" \
    --secrets "dburl=$DBURL" "dikey=$DI_KEY" \
    --env-vars "DATABASE_URL=secretref:dburl" "DOCINTEL_KEY=secretref:dikey" "DOCINTEL_ENDPOINT=$DI_ENDPOINT" $LIMITS \
    --ingress external --target-port 8080 --cpu 0.5 --memory 1.0Gi --min-replicas 1 --max-replicas 1 -o none
fi
FQDN="$(az containerapp show -n "$APP" -g "$RG" --query properties.configuration.ingress.fqdn -o tsv)"
az containerapp update -n "$APP" -g "$RG" --set-env-vars "PUBLIC_URL=https://$FQDN" -o none

say "Waiting for the app"
for i in $(seq 1 40); do
  code="$(curl -s -o /dev/null -w '%{http_code}' "https://$FQDN/readyz" || true)"
  [ "$code" = 200 ] && break; sleep 6
done
echo "readyz: $code"
echo "$FQDN" > deploy/.fqdn
echo
echo "Live at: https://$FQDN"
echo "Next: go run ./cmd/smoke https://$FQDN testdata/synth   (isolation, delete and cap checks against the live app)"
echo "Remember: set a budget alert in the portal (Cost Management > Budgets), and keep the spending limit ON."
