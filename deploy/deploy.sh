#!/usr/bin/env bash
# Creates everything Biomarkly needs on Azure and deploys it. Run from the repo root in Git Bash:
#   az login            (you do this: it opens a browser)
#   bash deploy/deploy.sh
# Safe to run again: it reuses what already exists. Nothing is created until you have signed in.
# Costs: see .10x/specs. The Azure spending limit on a free account is NOT changed by this script.
set -Eeuo pipefail
cd "$(dirname "$0")/.."

NAME="${BM_NAME:-biomarkly}"
RG="rg-$NAME"
SUFFIX_FILE="deploy/.state"
mkdir -p deploy
# rand <characters> <length>: random text. (pipefail is switched off inside, because head closes the pipe on purpose.)
rand() { set +o pipefail; LC_ALL=C tr -dc "$1" </dev/urandom | head -c "$2"; }
[ -f "$SUFFIX_FILE" ] || echo "SUFFIX=$(rand 'a-z0-9' 6)" > "$SUFFIX_FILE"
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

# The Azure CLI on Windows can end every line with a carriage return. Strip it so captured values are clean.
az() { command az "$@" | tr -d '\r'; }
trap 'echo >&2; echo >&2 "A step failed (see the message above). If it says a region or SKU is restricted for your subscription, run:  BM_REGION=<another region> bash deploy/deploy.sh   (for example southeastasia). The script is safe to run again."' ERR

az config set extension.use_dynamic_install=yes_without_prompt extension.dynamic_install_allow_preview=true >/dev/null 2>&1 || true
az extension add --name containerapp --upgrade --yes >/dev/null 2>&1 || true

say "Registering providers (one time)"
for p in Microsoft.App Microsoft.OperationalInsights Microsoft.ContainerRegistry Microsoft.DBforPostgreSQL Microsoft.CognitiveServices; do
  az provider register --namespace "$p" --wait >/dev/null
done

say "Choosing a region where all four services exist"
norm() { echo "$1" | tr -d ' \r' | tr 'A-Z' 'a-z'; }
has() { az provider show -n "$1" --query "resourceTypes[?resourceType=='$2'].locations[]" -o tsv | while read -r l; do [ "$(norm "$l")" = "$3" ] && echo yes; done | head -1; }
LOC=""
for cand in ${BM_REGION:-centralindia southindia southeastasia eastasia uaenorth westeurope northeurope eastus2 eastus}; do
  ok=1
  [ "$(has Microsoft.App managedEnvironments "$cand")" = yes ] || ok=0
  [ "$(has Microsoft.DBforPostgreSQL flexibleServers "$cand")" = yes ] || ok=0
  [ "$(has Microsoft.CognitiveServices accounts "$cand")" = yes ] || ok=0
  [ "$(has Microsoft.ContainerRegistry registries "$cand")" = yes ] || ok=0
  if [ $ok = 1 ] && ! az postgres flexible-server list-skus -l "$cand" -o none >/dev/null 2>&1; then echo "  $cand: Postgres is not available to this subscription, skipping"; ok=0; fi
  if [ $ok = 1 ]; then LOC="$cand"; break; fi
done
[ -n "$LOC" ] || { echo "No region has all services. Set BM_REGION and retry."; exit 1; }
echo "Region: $LOC"

say "Resource group"
az group show -n "$RG" >/dev/null 2>&1 || az group create -n "$RG" -l "$LOC" -o none

say "Container registry (Basic)"
az acr show -n "$ACR" -g "$RG" >/dev/null 2>&1 || az acr create -n "$ACR" -g "$RG" -l "$LOC" --sku Basic --admin-enabled true -o none

say "Building the image in the cloud (nothing is built on this laptop)"
# ACR Tasks is blocked on free subscriptions, so build with ko (no Docker needed) and push.
KO="$(go env GOPATH)/bin/ko"; [ -x "$KO" ] || [ -x "$KO.exe" ] || go install github.com/google/ko@latest
_P="$(az acr credential show -n "$ACR" --query 'passwords[0].value' -o tsv)"; _D="$(mktemp -d)"
printf '{"auths":{"%s.azurecr.io":{"auth":"%s"}}}' "$ACR" "$(printf '%s:%s' "$ACR" "$_P" | base64 -w0)" > "$_D/config.json"
DOCKER_CONFIG="$(cygpath -w "$_D" 2>/dev/null || echo "$_D")" KO_DOCKER_REPO="$ACR.azurecr.io/biomarkly" KO_DEFAULTBASEIMAGE=gcr.io/distroless/static-debian12:nonroot \
  "$KO" build ./cmd/biomarkly --bare --platform=linux/amd64 -t "$TAG" -t latest >/dev/null
rm -rf "$_D"
IMAGE="$ACR.azurecr.io/biomarkly:$TAG"

say "Postgres flexible server (smallest burstable size)"
SECRETS=deploy/.secrets.env
[ -f "$SECRETS" ] || echo "PGPASS=$(rand 'A-Za-z0-9' 32)" > "$SECRETS"
# shellcheck disable=SC1090
source "$SECRETS"
if ! az postgres flexible-server show -n "$PG" -g "$RG" >/dev/null 2>&1; then
  az postgres flexible-server create -n "$PG" -g "$RG" -l "$LOC" --tier Burstable --sku-name Standard_B1ms --storage-size 32 --version 16 \
    --admin-user bmadmin --admin-password "$PGPASS" --public-access 0.0.0.0 --yes -o none
fi
az postgres flexible-server db create -g "$RG" --server-name "$PG" --name biomarkly -o none 2>/dev/null || true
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
LIMITS="MAX_UPLOADS_PER_DAY=${MAX_UPLOADS_PER_DAY:-5} GLOBAL_UPLOADS_PER_DAY=${GLOBAL_UPLOADS_PER_DAY:-60} GLOBAL_OCR_PAGES_PER_DAY=${GLOBAL_OCR_PAGES_PER_DAY:-200} GLOBAL_SIGNUPS_PER_DAY=${GLOBAL_SIGNUPS_PER_DAY:-40} SIGNUPS_PER_IP_HOUR=${SIGNUPS_PER_IP_HOUR:-5} RETENTION_DAYS=${RETENTION_DAYS:-7}"
if az containerapp show -n "$APP" -g "$RG" >/dev/null 2>&1; then
  az containerapp secret set -n "$APP" -g "$RG" --secrets "dburl=$DBURL" "dikey=$DI_KEY" "acrpass=$ACR_PASS" -o none
  az containerapp update -n "$APP" -g "$RG" --image "$IMAGE" -o none
else
  az containerapp create -n "$APP" -g "$RG" --environment "$ENVN" --image "$IMAGE" \
    --registry-server "$ACR.azurecr.io" --registry-username "$ACR_USER" --registry-password "$ACR_PASS" \
    --secrets "dburl=$DBURL" "dikey=$DI_KEY" \
    --env-vars "DATABASE_URL=secretref:dburl" "DOCINTEL_KEY=secretref:dikey" "DOCINTEL_ENDPOINT=$DI_ENDPOINT" SIGNUPS_DISABLED=true READ_ONLY=true $LIMITS \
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
[ "$code" = 200 ] || { echo "The app did not become ready. Closing it."; az containerapp update -n "$APP" -g "$RG" --set-env-vars SIGNUPS_DISABLED=true READ_ONLY=true -o none; exit 1; }

say "Safety checks on the live app (two throwaway accounts, isolation, delete, upload limit)"
# The app is closed to new people until this passes.
az containerapp update -n "$APP" -g "$RG" --set-env-vars SIGNUPS_DISABLED=false READ_ONLY=false -o none
if go run ./cmd/smoke -caps "https://$FQDN" testdata/synth; then
  echo
  echo "ALL SAFETY CHECKS PASSED on the live app."
  echo "Live at: https://$FQDN"
else
  az containerapp update -n "$APP" -g "$RG" --set-env-vars SIGNUPS_DISABLED=true READ_ONLY=true -o none
  echo
  echo "SAFETY CHECKS FAILED. The app is CLOSED (sign-ups off, uploads off). Do not share the address."
  echo "Address (closed): https://$FQDN"
  exit 1
fi
echo "Remember: set a budget alert in the portal (Cost Management > Budgets), and keep the spending limit ON."
