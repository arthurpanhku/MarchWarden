#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
temporary="$(mktemp -d)"
trap 'rm -rf "$temporary"' EXIT
binary="$temporary/account-device-tests"
case "${1:-}" in
  '') ;;
  --biometric)
    : "${WARDEN_SIGNING_IDENTITY:?Biometric tests require a Developer ID identity}"
    : "${WARDEN_PROVISIONING_PROFILE:?Biometric tests require a provisioning profile}"
    bundle="$temporary/Warden.app"
    mkdir -p "$bundle/Contents/MacOS"
    cp "$WARDEN_PROVISIONING_PROFILE" "$bundle/Contents/embedded.provisionprofile"
    cat > "$bundle/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>io.github.arthurpanhku.warden</string><key>CFBundleExecutable</key><string>MarchWarden</string><key>CFBundlePackageType</key><string>APPL</string></dict></plist>
PLIST
    binary="$bundle/Contents/MacOS/Warden"
    ;;
  *) echo 'Usage: scripts/test-account-device.sh [--biometric]' >&2; exit 2 ;;
esac
source scripts/macos-build-env.sh
macos_check_toolchain
xcrun swiftc ${swift_flags[@]+"${swift_flags[@]}"} -O -parse-as-library -framework Security -framework LocalAuthentication \
  desktop/AccountDevice.swift desktop/AccountDeviceTests.swift -o "$binary"
if [[ "${1:-}" == --biometric ]]; then
  codesign --force --sign "$WARDEN_SIGNING_IDENTITY" --timestamp=none "$binary"
  signing_team="$(codesign -dv --verbose=4 "$binary" 2>&1 | sed -n 's/^TeamIdentifier=//p')"
  bash scripts/prepare-account-signing.sh "$WARDEN_PROVISIONING_PROFILE" "$signing_team" "$temporary/account.entitlements"
  codesign --force --sign "$WARDEN_SIGNING_IDENTITY" --options runtime --timestamp=none \
    --entitlements "$temporary/account.entitlements" "$bundle"
fi
"$binary" "$@"
