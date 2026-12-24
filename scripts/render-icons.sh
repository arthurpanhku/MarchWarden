#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
# Regenerates the committed application icons from assets/warden-app-icon.svg:
# logo.png (the macOS .icns, the Linux hicolor icon and the iOS/Android marks)
# and packaging/windows/Warden.ico. The outputs are committed, so this only has
# to run when the mark or its canvas changes.
#
# macOS only: it rasterizes with Cocoa's own SVG support, so the repository
# needs no third-party rasterizer. scripts/verify-windows-installer-icon.mjs
# compares a built installer's icon group against Warden.ico, so the .ico keeps
# the same seven sizes.
if [[ "$(uname -s)" != Darwin ]]; then echo 'scripts/render-icons.sh needs macOS.' >&2; exit 1; fi
case "${1:-}" in '') ;; *) echo 'Usage: scripts/render-icons.sh' >&2; exit 2 ;; esac

source=assets/warden-app-icon.svg
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

xcrun swiftc -O desktop/RenderSVG.swift -o "$stage/render-svg"

"$stage/render-svg" "$source" "$stage/logo.png" 1024
cp "$stage/logo.png" logo.png
# The mobile clients bundle the same square mark.
cp "$stage/logo.png" ui/src/logo.png

frames=()
for size in 16 24 32 48 64 128 256; do
  "$stage/render-svg" "$source" "$stage/ico-$size.png" "$size"
  frames+=("$stage/ico-$size.png")
done
python3 -I scripts/write-ico.py packaging/windows/Warden.ico "${frames[@]}"

echo "Wrote logo.png, ui/src/logo.png and packaging/windows/Warden.ico from $source."
