#!/usr/bin/env bash
# Scan the commits in the diff between a base ref and HEAD for secrets.
# Usage: scripts/ci/scan_secrets.sh [base-ref]   (default origin/main, else main)
# Allowlisted test fixtures and public identifiers live in .gitleaks.toml.
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"
base=${1:-origin/main}
git rev-parse --verify -q "$base^{commit}" >/dev/null || base=main
base=$(git merge-base "$base" HEAD)

gitleaks git \
	--config .gitleaks.toml \
	--log-opts="$base..HEAD" \
	--redact \
	--no-banner \
	--exit-code 1 \
	.
