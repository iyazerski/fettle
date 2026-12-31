#!/usr/bin/env bash
# Usage: scripts/build-native.sh [out-path]
# Compiles swift/*.swift into libfettle_native.dylib (weak-linking FoundationModels).
# Set UNIVERSAL=1 to build a universal (arm64 + x86_64) library, or GOARCH=arm64|amd64 for one arch.
set -euo pipefail

out=${1:-build/libfettle_native.dylib}
mkdir -p "$(dirname "$out")"

compile_one() {
  local target=$1 dest=$2
  local asr=()
  if [[ "$target" == arm64-* ]]; then
    scripts/tinyasr.sh
    asr=(-Xlinker -force_load -Xlinker build/tinyasr/aarch64-apple-darwin/release/libtinyasr.a)
  fi
  swiftc -emit-library -O -parse-as-library \
    -target "$target" \
    -Xlinker -install_name -Xlinker @rpath/libfettle_native.dylib \
    -Xlinker -weak_framework -Xlinker FoundationModels \
    -framework AppKit \
    -framework ApplicationServices \
    -framework AVFoundation \
    -framework CoreFoundation \
    -framework CoreGraphics \
    -framework Foundation \
    -framework Security \
    -o "$dest" \
    swift/*.swift ${asr[@]+"${asr[@]}"}
}

if [ "${UNIVERSAL:-}" = 1 ]; then
  tmp_arm="${out}.arm64"
  tmp_x64="${out}.x86_64"
  trap 'rm -f "$tmp_arm" "$tmp_x64"' EXIT
  compile_one arm64-apple-macos13.0 "$tmp_arm"
  compile_one x86_64-apple-macos13.0 "$tmp_x64"
  lipo -create -output "$out" "$tmp_arm" "$tmp_x64"
  exit 0
fi

case "${GOARCH:-$(uname -m)}" in
  arm64) target=arm64-apple-macos13.0 ;;
  amd64|x86_64) target=x86_64-apple-macos13.0 ;;
  *) echo "Unsupported arch: ${GOARCH:-$(uname -m)}" >&2; exit 1 ;;
esac

compile_one "$target" "$out"
