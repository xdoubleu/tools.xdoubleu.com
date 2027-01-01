#!/usr/bin/env bash
# Packages the built Swift kobo-gateway into KoboGateway.app, the DMG for a
# signed-in first install, a Sparkle zip archive, and its signed appcast.
# macOS only. Run via `make dist` after `make build`.
set -euo pipefail

RELEASE="${RELEASE:-dev}"
BUILD="${BUILD:-$(git rev-list --count HEAD 2>/dev/null || echo 1)}"
VERSION="${VERSION:-$BUILD}"
UPDATE_PUBKEY="${UPDATE_PUBLIC_KEY:-}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="${BIN:-$ROOT/.build/release/kobo-gateway}"
DIST="$ROOT/dist/kobo-gateway"
APP="$DIST/KoboGateway.app"
FEED_DIR="$DIST/feed"

if [[ ! -f "$BIN" ]]; then
  echo "error: $BIN not found — run 'make build' first" >&2
  exit 1
fi

SPARKLE_FRAMEWORK="$ROOT/Vendor/Sparkle.xcframework/macos-arm64_x86_64/Sparkle.framework"
if [[ -z "$SPARKLE_FRAMEWORK" || ! -d "$SPARKLE_FRAMEWORK" ]]; then
  echo "error: Sparkle.framework not found under Vendor; run scripts/fetch-sparkle.sh" >&2
  exit 1
fi

rm -rf "$DIST"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources" "$APP/Contents/Frameworks" "$FEED_DIR"

cp "$BIN" "$APP/Contents/MacOS/kobo-gateway"
chmod +x "$APP/Contents/MacOS/kobo-gateway"
install_name_tool -add_rpath "@executable_path/../Frameworks" "$APP/Contents/MacOS/kobo-gateway" 2>/dev/null || true

cp -R "$SPARKLE_FRAMEWORK" "$APP/Contents/Frameworks/Sparkle.framework"

sed -e "s/__BUILD__/$BUILD/g" \
    -e "s/__VERSION__/$VERSION/g" \
    -e "s/__RELEASE__/$RELEASE/g" \
    -e "s/__UPDATE_PUBKEY__/$UPDATE_PUBKEY/g" \
    "$ROOT/Assets/Info.plist" > "$APP/Contents/Info.plist"

cp "$ROOT/Assets/menubar-template.png" "$APP/Contents/Resources/menubar-template.png"

ICONSET_PARENT="$(mktemp -d)"
ICONSET="$ICONSET_PARENT/AppIcon.iconset"
mkdir -p "$ICONSET"
for size in 16 32 128 256 512; do
  sips -z "$size" "$size" "$ROOT/Assets/appicon.png" --out "$ICONSET/icon_${size}x${size}.png" >/dev/null
  double=$((size * 2))
  sips -z "$double" "$double" "$ROOT/Assets/appicon.png" --out "$ICONSET/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "$APP/Contents/Resources/AppIcon.icns"
rm -rf "$ICONSET_PARENT"

# Sign inside-out so Sparkle's nested helpers carry a valid seal too. Ad-hoc:
# no Apple Developer account or secrets, same as the Go helper before it.
FRAMEWORK="$APP/Contents/Frameworks/Sparkle.framework"
sign() { codesign --force --sign - "$1"; }
for helper in \
  "$FRAMEWORK/Versions/B/Autoupdate" \
  "$FRAMEWORK/Versions/B/Updater.app" \
  "$FRAMEWORK/Versions/B/XPCServices/Installer.xpc" \
  "$FRAMEWORK/Versions/B/XPCServices/Downloader.xpc"; do
  [[ -e "$helper" ]] && sign "$helper"
done
sign "$FRAMEWORK"
sign "$APP"
codesign --verify --strict "$APP"

# The signed-in Books settings page links this DMG.
STAGING="$(mktemp -d)"
cp -R "$APP" "$STAGING/"
ln -s /Applications "$STAGING/Applications"
hdiutil create -volname "Kobo Gateway" -srcfolder "$STAGING" -ov -format UDZO \
  "$DIST/kobo-gateway.dmg" >/dev/null
rm -rf "$STAGING"

# Sparkle updates: signed zip plus appcast under the authenticated feed path.
ARCHIVE_NAME="KoboGateway-${BUILD}.zip"
ditto -c -k --keepParent "$APP" "$FEED_DIR/$ARCHIVE_NAME"

SIGN_UPDATE="${SIGN_UPDATE:-$ROOT/Vendor/bin/sign_update}"
if [[ ! -x "$SIGN_UPDATE" && -n "${SPARKLE_TOOLS_DIR:-}" ]]; then
  SIGN_UPDATE="$SPARKLE_TOOLS_DIR/sign_update"
fi
if [[ -z "$SIGN_UPDATE" || ! -x "$SIGN_UPDATE" ]]; then
  echo "error: set SIGN_UPDATE (or SPARKLE_TOOLS_DIR) to Sparkle's sign_update" >&2
  exit 1
fi
if [[ -z "${KOBO_GATEWAY_SIGNING_KEY:-}" ]]; then
  echo "error: KOBO_GATEWAY_SIGNING_KEY is required to sign the Sparkle feed" >&2
  exit 1
fi

ARCHIVE_LEN="$(stat -f%z "$FEED_DIR/$ARCHIVE_NAME")"
SIGNATURE="$(printf '%s' "$KOBO_GATEWAY_SIGNING_KEY" | "$SIGN_UPDATE" --ed-key-file - -p "$FEED_DIR/$ARCHIVE_NAME")"

cat > "$FEED_DIR/appcast.xml" <<EOF
<?xml version="1.0" encoding="utf-8"?>
<rss version="2.0" xmlns:sparkle="http://www.andymatuschak.org/xml-namespaces/sparkle">
  <channel>
    <title>Kobo Gateway</title>
    <description>Kobo Gateway updates from Books.</description>
    <language>en</language>
    <item>
      <title>Kobo Gateway ${VERSION}</title>
      <sparkle:version>${BUILD}</sparkle:version>
      <sparkle:shortVersionString>${VERSION}</sparkle:shortVersionString>
      <sparkle:minimumSystemVersion>13.0</sparkle:minimumSystemVersion>
      <enclosure url="https://books.xdoubleu.com/downloads/kobo-gateway/${ARCHIVE_NAME}" length="${ARCHIVE_LEN}" type="application/octet-stream" sparkle:edSignature="${SIGNATURE}" />
    </item>
  </channel>
</rss>
EOF
printf '%s' "$KOBO_GATEWAY_SIGNING_KEY" | "$SIGN_UPDATE" --ed-key-file - --disable-signing-warning "$FEED_DIR/appcast.xml" >/dev/null

echo -n "$RELEASE" > "$DIST/RELEASE"

for artifact in \
  "$DIST/kobo-gateway.dmg" \
  "$FEED_DIR/$ARCHIVE_NAME" \
  "$FEED_DIR/appcast.xml" \
  "$DIST/RELEASE"; do
  [[ -s "$artifact" ]] || { echo "error: missing or empty $artifact" >&2; exit 1; }
done

echo "packaged $DIST/kobo-gateway.dmg and $FEED_DIR (appcast.xml + $ARCHIVE_NAME)"
