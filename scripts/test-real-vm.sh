#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
# The test executable becomes Lima's hostagent. On macOS it therefore needs
# the same virtualization entitlement as the shipped CLI, not go test's
# default ad-hoc signature. No developer certificate is required.
go_command="${GO:-go}"
test_tags="e2e${WARDEN_TEST_TAGS:+,$WARDEN_TEST_TAGS}"
runner_dir=$(mktemp -d "${TMPDIR:-/tmp}/warden-vm-test.XXXXXX")
trap 'rm -rf "$runner_dir"' EXIT
binary="$runner_dir/vm.test"
"$go_command" test -c -tags "$test_tags" -o "$binary" ./internal/vm
if [[ $(uname -s) == Darwin ]]; then
  codesign --force --sign - --entitlements third_party/lima/vz.entitlements "$binary"
  codesign --verify --strict "$binary"
fi
"$binary" -test.v -test.count=1 -test.run '^TestLimaBoot$' -test.timeout "${WARDEN_VM_TEST_TIMEOUT:-45m}" | tee "$runner_dir/result.log"
if ! grep -q '^--- PASS: TestLimaBoot ' "$runner_dir/result.log"; then
  echo 'The real VM test did not run successfully (a skipped test is not acceptance). Run make assets first.' >&2
  exit 1
fi
