#!/usr/bin/env bash
# Builds and start-checks the given app images in one buildx bake solve. Shared
# Dockerfile stages are built once for all apps instead of once per app, and
# the checks run in parallel on the same runner.
# Usage: scripts/images/build_app_images.sh <app>...
set -euo pipefail
[ $# -gt 0 ] || exit 0
cd "$(git rev-parse --show-toplevel)"
bake=$(mktemp)
trap 'rm -f "$bake"' EXIT

jq -n --args '
	{
		group: {
			default: {
				targets: [$ARGS.positional[] | "app-" + .]
			}
		},
		target: (
			reduce $ARGS.positional[] as $app ({};
				.["app-" + $app] = {
					context: ".",
					dockerfile: "common/web/server/Dockerfile",
					target: "app",
					args: {APP: $app},
					tags: ["ci-local-" + $app],
					labels: {service: ("tools-xdoubleu-com-" + $app)},
					"cache-from": ["type=gha,scope=" + $app],
					"cache-to": ["type=gha,scope=" + $app + ",mode=max"]
				}
			)
		)
	}
' "$@" >"$bake"

docker buildx bake --file "$bake" --load --jobs "${IMAGE_BUILD_JOBS:-2}"
printf '%s\n' "$@" | xargs -P "${START_CHECK_JOBS:-4}" -I{} \
	scripts/images/check_app_starts.sh "ci-local-{}" "{}"
