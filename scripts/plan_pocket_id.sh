#!/usr/bin/env bash
# Plans pocket-id/ against an empty Pocket ID of its own, so without any key:
# `validate` doesn't see what only goes wrong while planning. Only a plan: applying
# downloads the icon of an app that may not be there yet.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
work=$(mktemp -d)
name=plan-pocket-id-$$
trap 'docker rm -fv "$name" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
mkdir -p "$work/platform/api" "$work/config"
cp config/app-keys.json "$work/config"
cp -R pocket-id "$work"
cp -R platform/api/access "$work/platform/api"
for icon in apps/*/web/icon.svg; do
	mkdir -p "$work/$(dirname "$icon")"
	cp "$icon" "$work/$icon"
done

image=$(sed -n 's/^FROM //p' services/pocket-id/Dockerfile | tail -1)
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

cat >"$work/pocket-id/plan_override.tf" <<EOF
terraform {
  backend "local" {}
}
provider "pocketid" {
  base_url = "$address"
}
EOF
export TF_VAR_cloudflare_callback_url=https://test.cloudflareaccess.com/cdn-cgi/access/callback
# As main.yml fills it in, with made-up values: an app that is missing there fails here.
TF_VAR_client_secrets=$(sed -n 's/^ *\({"polls": .*}\)$/\1/p' .github/workflows/main.yml |
	sed 's/\${{[^}]*}}/00000000000000000000000000000000/g')
APPS_KEY=$(printf '0%.0s' {1..64})
export TF_VAR_client_secrets APPS_KEY
source scripts/app_keys.sh
TF_VAR_client_secrets=$(scripts/client_secrets.sh)

rm -rf "$work/pocket-id/.terraform"
tofu -chdir="$work/pocket-id" init -input=false >/dev/null
tofu -chdir="$work/pocket-id" plan -input=false -lock=false
