#!/usr/bin/env bash
# Prints $TF_VAR_client_secrets with those of the apps in config/app-keys.json added.
# Usage: source scripts/app_keys.sh; scripts/client_secrets.sh
set -euo pipefail
jq -c --argjson old "$TF_VAR_client_secrets" \
	'$old + with_entries(.value = env[(.key | ascii_upcase) + "_CLIENT_SECRET"])' \
	"$(dirname "${BASH_SOURCE[0]}")/../config/app-keys.json"
