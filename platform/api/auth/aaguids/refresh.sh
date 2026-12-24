#!/usr/bin/env bash
# Rewrites aaguids.json from passkeydeveloper/passkey-authenticator-aaguids
# (names only), sorted by AAGUID. Needs network and jq.
set -euo pipefail
cd "$(dirname "$0")"
curl -fsSL https://raw.githubusercontent.com/passkeydeveloper/passkey-authenticator-aaguids/main/combined_aaguid.json |
  jq -S 'map_values(.name)' >aaguids.json
