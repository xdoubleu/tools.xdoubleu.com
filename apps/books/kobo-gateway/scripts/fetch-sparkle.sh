#!/usr/bin/env bash
# Fetches the pinned Sparkle release (SwiftPM binary artifact + sign_update).
set -euo pipefail

VERSION="2.11.2"
SHA256="0510ce38ba0f7404ea1898c90eb6126990f995fca74e6d0e6145651e5896fa68"
URL="https://github.com/sparkle-project/Sparkle/releases/download/${VERSION}/Sparkle-for-Swift-Package-Manager.zip"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VENDOR="$ROOT/Vendor"

if [[ -d "$VENDOR/Sparkle.xcframework" && -x "$VENDOR/bin/sign_update" ]]; then
  exit 0
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
curl -fsSL "$URL" -o "$tmp/sparkle.zip"
actual="$(shasum -a 256 "$tmp/sparkle.zip" | awk '{print $1}')"
if [[ "$actual" != "$SHA256" ]]; then
  echo "error: Sparkle zip checksum mismatch: $actual" >&2
  exit 1
fi
mkdir -p "$VENDOR/bin"
unzip -q "$tmp/sparkle.zip" 'Sparkle.xcframework/*' -d "$VENDOR"
unzip -q "$tmp/sparkle.zip" bin/sign_update bin/generate_keys -d "$tmp/tools"
cp "$tmp/tools/bin/sign_update" "$tmp/tools/bin/generate_keys" "$VENDOR/bin/"
chmod +x "$VENDOR/bin/sign_update" "$VENDOR/bin/generate_keys"
