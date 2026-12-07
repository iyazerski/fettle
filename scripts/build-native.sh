#!/usr/bin/env bash
# Usage: scripts/build-native.sh [out-path]
# Compiles swift/fettle_native.swift into libfettle_native.dylib (weak-linking FoundationModels).
set -euo pipefail

out=${1:-build/libfettle_native.dylib}
mkdir -p "$(dirname "$out")"

arch_flag=()
if [ -n "${GOARCH:-}" ]; then
  case "$GOARCH" in
    arm64) arch_flag=(-target arm64-apple-macos15.0) ;;
    amd64) arch_flag=(-target x86_64-apple-macos15.0) ;;
  esac
fi

swiftc -emit-library -O -parse-as-library \
  "${arch_flag[@]}" \
  -Xlinker -install_name -Xlinker @rpath/libfettle_native.dylib \
  -Xlinker -weak_framework -Xlinker FoundationModels \
  -framework AppKit \
  -framework ApplicationServices \
  -framework AVFoundation \
  -framework CoreFoundation \
  -framework CoreGraphics \
  -framework Foundation \
  -framework Security \
  -framework Speech \
  -o "$out" \
  swift/fettle_native.swift
