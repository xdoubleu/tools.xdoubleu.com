#!/usr/bin/env bash
# Recomputes srcHash/vendorHash in flake.nix for every buildGoTool whose pinned
# version no longer matches its srcHash (a Renovate version bump). Needs network.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
fake=sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=

# field NAME KEY: the value of `KEY = "…";` inside NAME's build block.
field() {
	awk -v n="$1" -v k="$2" '
		$0 ~ "pname = \"" n "\"" { on = 1 }
		on && $1 == k { gsub(/^[^"]*"|";?$/, ""); print; exit }' flake.nix
}

# setfield NAME KEY VALUE
setfield() {
	sed -i -E "/pname = \"$1\"/,/description =/ s|($2 = )\"[^\"]*\"|\1\"$3\"|" flake.nix
}

for name in $(grep -oE 'pname = "[^"]+"' flake.nix | cut -d'"' -f2); do
	version=$(field "$name" version)
	owner=$(field "$name" owner)
	repo=$(field "$name" repo)
	src=$(nix flake prefetch "github:$owner/$repo/v$version" --json | jq -r .hash)
	[ "$src" != "$(field "$name" srcHash)" ] || continue
	echo "$name $version: srcHash -> $src"
	setfield "$name" srcHash "$src"
	grep -A12 "pname = \"$name\"" flake.nix | grep -q 'vendorHash = null' && continue
	setfield "$name" vendorHash "$fake"
	log=$(nix build --no-link ".#$name" 2>&1 || true)
	vendor=$(sed -n 's/^ *got: *//p' <<<"$log" | head -1)
	if [ -z "$vendor" ]; then
		echo "$log" >&2
		echo "no vendorHash reported for $name" >&2
		exit 1
	fi
	echo "$name $version: vendorHash -> $vendor"
	setfield "$name" vendorHash "$vendor"
done
