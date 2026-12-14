#!/usr/bin/env bash
# Copyright 2026 Colin Meeks
# SPDX-License-Identifier: Apache-2.0
#
# Builds Kooper Console.app for macOS: one universal binary (Apple silicon
# and Intel), signed with the hardened runtime, and notarised and stapled
# when Apple credentials are given, so a downloaded copy opens without
# Gatekeeper's warning. Writes dist/kc-VERSION-macos-app.zip.
#
#   scripts/macos-app.sh VERSION LDFLAGS
#
# Signing (otherwise the app is signed ad hoc: fine on this Mac, blocked
# by Gatekeeper on others):
#   MACOS_SIGN_IDENTITY  "Developer ID Application: NAME (TEAMID)"
# Notarising, with an App Store Connect API key (as CI does):
#   NOTARY_KEY           path to the AuthKey_XXXX.p8 file
#   NOTARY_KEY_ID        its key ID
#   NOTARY_ISSUER        its issuer ID
# or with credentials kept by `xcrun notarytool store-credentials`:
#   NOTARY_PROFILE       the profile's name
# REQUIRE_NOTARIZED=1 fails instead of writing an app that isn't.
set -euo pipefail

version=${1:?usage: macos-app.sh VERSION LDFLAGS}
ldflags=${2:-}
[ "$(uname -s)" = Darwin ] || { echo "macos-app.sh: this builds on macOS" >&2; exit 1; }

if [ "${REQUIRE_NOTARIZED:-}" = 1 ] && { [ -z "${MACOS_SIGN_IDENTITY:-}" ] || [ -z "${NOTARY_KEY:-}${NOTARY_PROFILE:-}" ]; }; then
	echo "macos-app.sh: REQUIRE_NOTARIZED is set, but there's no signing identity or notary credentials" >&2
	exit 1
fi

root=$(cd "$(dirname "$0")/.." && pwd)
dist="$root/dist"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
app="$work/Kooper Console.app"
out="$dist/kc-$version-macos-app.zip"

echo "Building kc $version for Apple silicon and Intel"
for arch in arm64 amd64; do
	(cd "$root" && CGO_ENABLED=1 GOOS=darwin GOARCH=$arch go build -trimpath -ldflags "$ldflags" -o "$work/kc-$arch" ./cmd/kc)
done
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
lipo -create -output "$app/Contents/MacOS/kc" "$work/kc-arm64" "$work/kc-amd64"
cp "$root/assets/kc.icns" "$app/Contents/Resources/kc.icns"
sed "s/@VERSION@/$version/g" "$root/assets/Info.plist" > "$app/Contents/Info.plist"
plutil -lint "$app/Contents/Info.plist" >/dev/null

identity=${MACOS_SIGN_IDENTITY:--}
if [ "$identity" = - ]; then
	echo "Signing ad hoc (no MACOS_SIGN_IDENTITY): other Macs will block this app"
else
	echo "Signing as $identity"
fi
sign=(--force --options runtime --entitlements "$root/assets/kc.entitlements" --sign "$identity")
[ "$identity" = - ] || sign+=(--timestamp) # Apple's timestamp: needed to notarise
codesign "${sign[@]}" "$app"
codesign --verify --strict --verbose=2 "$app"

notarize=()
if [ -n "${NOTARY_KEY:-}" ]; then
	notarize=(--key "$NOTARY_KEY" --key-id "${NOTARY_KEY_ID:?NOTARY_KEY_ID}" --issuer "${NOTARY_ISSUER:?NOTARY_ISSUER}")
elif [ -n "${NOTARY_PROFILE:-}" ]; then
	notarize=(--keychain-profile "$NOTARY_PROFILE")
fi

mkdir -p "$dist"
rm -f "$out"
if [ ${#notarize[@]} -gt 0 ] && [ "$identity" != - ]; then
	echo "Notarising (this takes a few minutes)"
	ditto -c -k --keepParent "$app" "$work/upload.zip"
	xcrun notarytool submit "$work/upload.zip" "${notarize[@]}" --wait --timeout 30m --output-format json > "$work/notary.json"
	status=$(plutil -extract status raw "$work/notary.json" 2>/dev/null || echo unknown)
	if [ "$status" != Accepted ]; then
		id=$(plutil -extract id raw "$work/notary.json" 2>/dev/null || echo "")
		echo "macos-app.sh: notarisation $status" >&2
		[ -n "$id" ] && xcrun notarytool log "$id" "${notarize[@]}" >&2 || true
		exit 1
	fi
	xcrun stapler staple "$app"
	spctl --assess --type execute --verbose=2 "$app"
else
	echo "Not notarised: no NOTARY_KEY or NOTARY_PROFILE, or no signing identity"
fi

ditto -c -k --sequesterRsrc --keepParent "$app" "$out"
echo "  $out"
