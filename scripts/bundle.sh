#!/usr/bin/env bash
# Usage: scripts/bundle.sh <binary> <dylib> <version> <out-dir>
# FETTLE_DEV must match the binary's build flavor (-tags dev).
# Set FETTLE_SIGN_IDENTITY for a stable Accessibility grant across rebuilds.
set -euo pipefail

binary=$1
dylib=$2
version=$3
out=$4

if [ "${FETTLE_DEV:-}" = 1 ]; then
  name="Fettle Dev"
  id=dev.iyazerski.fettle.dev
  executable=fettle-dev
else
  name=Fettle
  id=dev.iyazerski.fettle
  executable=fettle
fi

app="$out/$name.app"
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Frameworks" "$app/Contents/Resources"
cp "$binary" "$app/Contents/MacOS/$executable"
cp "$dylib" "$app/Contents/Frameworks/libfettle_native.dylib"
cp assets/Fettle.icns "$app/Contents/Resources/Fettle.icns"
cp LICENSE THIRD_PARTY_LICENSES.md "$app/Contents/Resources/"
scripts/quill.sh "$app"
sed -e "s/@VERSION@/$version/g" -e "s/@NAME@/$name/g" -e "s/@BUNDLE_ID@/$id/g" \
  -e "s/@EXECUTABLE@/$executable/g" assets/Info.plist >"$app/Contents/Info.plist"

sign_base=(--force --sign "${FETTLE_SIGN_IDENTITY:--}")
if [ -n "${FETTLE_SIGN_KEYCHAIN:-}" ]; then
  sign_base+=(--keychain "$FETTLE_SIGN_KEYCHAIN")
fi
sign_app=("${sign_base[@]}" --identifier "$id")
case "${FETTLE_SIGN_IDENTITY:-}" in
  "Developer ID Application:"*)
    sign_base+=(--options runtime --timestamp)
    sign_app+=(--options runtime --timestamp --entitlements assets/entitlements.plist)
    ;;
esac

# Sign nested code before the app bundle.
codesign "${sign_base[@]}" --identifier "$id.quill-speech" "$app/Contents/Helpers/quill-speech"
codesign "${sign_base[@]}" "$app/Contents/Frameworks/libfettle_native.dylib"
codesign "${sign_app[@]}" "$app"
echo "$app"
