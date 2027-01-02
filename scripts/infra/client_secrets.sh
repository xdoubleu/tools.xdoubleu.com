#!/usr/bin/env bash
# Prints what the gateway signs in to Pocket ID with, for every app in
# infra/config/app-keys.json, as infra/pocket-id/'s variable client_secrets.
# Usage: source scripts/infra/app_keys.sh; scripts/infra/client_secrets.sh
set -euo pipefail
jq -c 'with_entries(.value = env[(.key | ascii_upcase) + "_CLIENT_SECRET"])' \
	"$(dirname "${BASH_SOURCE[0]}")/../../infra/config/app-keys.json"
