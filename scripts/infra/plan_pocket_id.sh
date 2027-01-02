#!/usr/bin/env bash
# Plans infra/pocket-id/ against an empty Pocket ID of its own, so without any key:
# `validate` doesn't see what only goes wrong while planning. Only a plan: applying
# downloads the icon of an app that may not be there yet.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/../.."
work=$(mktemp -d)
name=plan-pocket-id-$$
trap 'docker rm -fv "$name" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
mkdir -p "$work/common/api" "$work/infra/config"
cp infra/config/app-keys.json "$work/infra/config"
mkdir -p "$work/infra"
cp -R infra/pocket-id "$work/infra/pocket-id"
cp -R common/api/access "$work/common/api"
for icon in apps/*/web/icon.svg; do
	mkdir -p "$work/$(dirname "$icon")"
	cp "$icon" "$work/$icon"
done

image=$(sed -n 's/^FROM //p' infra/services/pocket-id/Dockerfile | tail -1)
export POCKETID_API_TOKEN=0000000000000000000000000000000000000000
docker run -d --name "$name" -p 127.0.0.1::1411 -e APP_URL=http://localhost \
	-e ENCRYPTION_KEY="$(openssl rand -hex 32)" -e STATIC_API_KEY="$POCKETID_API_TOKEN" \
	-e ANALYTICS_DISABLED=true "$image" >/dev/null
address=http://$(docker port "$name" 1411 | head -1)
curl -fsS --retry 30 --retry-delay 1 --retry-all-errors "$address/healthz" >/dev/null 2>&1

# What was there before this folder: the client it signs in as, and one made by hand.
client() {
	curl -fsS -H "X-API-Key: $POCKETID_API_TOKEN" -H 'Content-Type: application/json' \
		"$address/api/admin/clients" -d "$1" >/dev/null
}
client '{"id":"opentofu","name":"OpenTofu","callbackURLs":[]}'
client '{"id":"made-by-hand","name":"Cloudflare One","callbackURLs":[]}'

cat >"$work/infra/pocket-id/plan_override.tf" <<EOF
terraform {
  backend "local" {}
}
provider "pocketid" {
  base_url = "$address"
}
EOF
export TF_VAR_cloudflare_callback_url=https://test.cloudflareaccess.com/cdn-cgi/access/callback
# As main.yml does it, with a made-up main key.
APPS_KEY=$(printf '0%.0s' {1..64})
export APPS_KEY
source scripts/infra/app_keys.sh
TF_VAR_client_secrets=$(scripts/infra/client_secrets.sh)
export TF_VAR_client_secrets

rm -rf "$work/infra/pocket-id/.terraform"
tofu -chdir="$work/infra/pocket-id" init -input=false >/dev/null
tofu -chdir="$work/infra/pocket-id" plan -input=false -lock=false
