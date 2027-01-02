#!/usr/bin/env bash
# Warns about containers running on the server that nothing in this repo
# deploys any more. Kamal and Compose only clean up inside what they still know.
# Usage: scripts/kamal/check_leftover_containers.sh user@host
set -euo pipefail
cd "$(dirname "$0")/../.."

known=$(
	echo kamal-proxy
	sed -n 's/^service: *//p' infra/config/deploy*.yml
	# deploy.app.yml stands for every app with a program of its own.
	for dir in apps/*/; do app=$(basename "$dir"); [ -e "apps/$app/api/cmd/main.go" ] && echo "tools-xdoubleu-com-$app"; done
	for f in infra/*-compose.yml; do basename "$f" -compose.yml; done
)
ssh "$1" 'docker ps --format "{{.Names}} {{.Label \"service\"}}{{.Label \"com.docker.compose.project\"}}"' |
	while read -r name owner; do
		grep -qxF -- "${owner:-$name}" <<<"$known" ||
			echo "::warning::$name runs on the server but nothing in the repo deploys it; remove it by hand"
	done
