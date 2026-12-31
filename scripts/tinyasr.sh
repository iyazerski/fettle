#!/usr/bin/env bash
# Fetch only source. Model downloads are opt-in at runtime.
set -euo pipefail
rev=$(cat internal/dictation/revision)
src="build/tinyasr-$rev"
if [ ! -f "$src/Cargo.toml" ]; then
  rm -rf "$src"
  git init -q "$src"
  git -C "$src" remote add origin https://github.com/dkaraush/tinyasr.git
  git -C "$src" sparse-checkout set src
  git -C "$src" fetch --depth=1 --filter=blob:none origin "$rev"
  git -C "$src" checkout -q --detach "$rev"
fi
MACOSX_DEPLOYMENT_TARGET=13.0 cargo build --manifest-path "$src/Cargo.toml" \
  --release --features c-api --target aarch64-apple-darwin --target-dir build/tinyasr
