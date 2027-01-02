#!/usr/bin/env bash
# Uploads the host runtime stack (gateway, Pocket ID, pocket-id-proxy) and its
# env/secret files to the server and applies it with Docker Compose. Runs on the
# GitHub runner after the VPN and SSH key are set up, from deploy-apps.yml.
# Required env: KAMAL_SERVER_IP, APPS_KEY, ORIGIN_CERT_PEM, ORIGIN_KEY_PEM,
# GATEWAY_COOKIE_SECRET, GATEWAY_POCKET_ID_CLIENT_SECRET,
# POCKET_ID_ENCRYPTION_KEY, POCKET_ID_DB_DSN, SERVICES_R2_ENDPOINT,
# POCKET_ID_R2_ACCESS_KEY_ID, POCKET_ID_R2_SECRET_ACCESS_KEY, EMAIL_FROM,
# RESEND_API_KEY, GITHUB_SHA.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
HOST=${RUNTIME_HOST:-deploy@${KAMAL_SERVER_IP:?KAMAL_SERVER_IP is required}}
DEST=/home/deploy/runtime

on_host() { ssh "$HOST" "$@"; }

escape() {
	local value=${1:-}
	printf '%s' "${value//$'\n'/\\n}"
}

write_var() { # local file NAME [SOURCE_ENV_NAME]
	local file=$1 name=$2 source=${3:-$2}
	printf '%s=%s\n' "$name" "$(escape "${!source:-}")" >>"$file"
}

source "$ROOT_DIR/scripts/infra/app_keys.sh"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
umask 077

cp "$ROOT_DIR/infra/runtime/compose.yml" "$work/compose.yml"
cp "$ROOT_DIR/infra/runtime/gateway.env" "$work/gateway.env"
cp "$ROOT_DIR/infra/runtime/pocket-id.env" "$work/pocket-id.env"
cp "$ROOT_DIR/infra/runtime/pocket-id-proxy.env" "$work/pocket-id-proxy.env"

gateway_secrets="$work/gateway.secrets.env"
write_var "$gateway_secrets" ORIGIN_CERT_PEM
write_var "$gateway_secrets" ORIGIN_KEY_PEM
write_var "$gateway_secrets" OIDC_COOKIE_SECRET GATEWAY_COOKIE_SECRET
for app in $(jq -r 'keys[]' "$ROOT_DIR/infra/config/app-keys.json"); do
	upper=$(printf '%s' "$app" | tr '[:lower:]' '[:upper:]')
	write_var "$gateway_secrets" "${upper}_CLIENT_SECRET"
	write_var "$gateway_secrets" "${upper}_GATEWAY_KEY"
done

pocket_secrets="$work/pocket-id.secrets.env"
write_var "$pocket_secrets" ENCRYPTION_KEY POCKET_ID_ENCRYPTION_KEY
write_var "$pocket_secrets" DB_CONNECTION_STRING POCKET_ID_DB_DSN
write_var "$pocket_secrets" S3_ENDPOINT SERVICES_R2_ENDPOINT
write_var "$pocket_secrets" S3_ACCESS_KEY_ID POCKET_ID_R2_ACCESS_KEY_ID
write_var "$pocket_secrets" S3_SECRET_ACCESS_KEY POCKET_ID_R2_SECRET_ACCESS_KEY
write_var "$pocket_secrets" SMTP_FROM EMAIL_FROM
write_var "$pocket_secrets" SMTP_PASSWORD RESEND_API_KEY

proxy_secrets="$work/pocket-id-proxy.secrets.env"
write_var "$proxy_secrets" POCKET_ID_CLIENT_SECRET GATEWAY_POCKET_ID_CLIENT_SECRET

printf 'RELEASE=%s\n' "${GITHUB_SHA:?GITHUB_SHA is required}" >"$work/.env"

DB_PASSWORD="${POCKET_ID_DB_PASSWORD:?POCKET_ID_DB_PASSWORD is required}" \
	"$ROOT_DIR/scripts/infra/ensure_service_database.sh" "$HOST" pocket_id

on_host "umask 077; mkdir -p $DEST"
for file in compose.yml gateway.env pocket-id.env pocket-id-proxy.env \
	gateway.secrets.env pocket-id.secrets.env pocket-id-proxy.secrets.env .env; do
	on_host "umask 077; cat > $DEST/$file" <"$work/$file"
done

if [ -n "${KAMAL_REGISTRY_USERNAME:-}" ] && [ -n "${KAMAL_REGISTRY_PASSWORD:-}" ]; then
	printf '%s\n' "$KAMAL_REGISTRY_PASSWORD" |
		on_host "docker login ghcr.io --username '$KAMAL_REGISTRY_USERNAME' --password-stdin >/dev/null"
fi
on_host "cd $DEST && docker compose pull"
# Old Kamal containers (and any previous Compose containers) must be gone before
# Compose takes the fixed names and port 443.
on_host 'for s in gateway pocket-id pocket-id-proxy; do ids=$(docker ps -aq --filter label=service=$s); [ -z "$ids" ] || docker rm -f $ids >/dev/null; done'
on_host "cd $DEST && docker compose up -d --remove-orphans"
