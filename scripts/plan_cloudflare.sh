#!/usr/bin/env bash
# Plans cloudflare/ against a pretend Cloudflare (pretend_cloudflare.py), so without
# any key: `validate` doesn't see what only goes wrong while planning. A right that is
# missing, or a value Cloudflare refuses, still shows only in cloudflare-apply.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
work=$(mktemp -d)
trap 'kill "${server:-}" 2>/dev/null || true; rm -rf "$work"' EXIT
cp cloudflare/*.tf cloudflare/.terraform.lock.hcl "$work"
printf 'terraform {\n  backend "local" {}\n}\n' >"$work/backend_override.tf"

python3 -I scripts/pretend_cloudflare.py "$work/port" &
server=$!
for _ in $(seq 50); do [ -s "$work/port" ] || sleep 0.1; done
CLOUDFLARE_BASE_URL="http://127.0.0.1:$(cat "$work/port")/client/v4"
export CLOUDFLARE_BASE_URL
export TF_VAR_api_token=0000000000000000000000000000000000000000
export TF_VAR_account_id=account TF_VAR_server_ip=192.0.2.1
export TF_VAR_pocket_id_client_secret=00000000000000000000000000000000

tofu -chdir="$work" init -input=false >/dev/null
tofu -chdir="$work" plan -input=false -lock=false
