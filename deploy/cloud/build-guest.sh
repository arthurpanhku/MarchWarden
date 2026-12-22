#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."

# The Debian base is a multi-platform manifest and the shared tool installer
# supports both architectures, so a native arm64 server can build its own image.
case "$(uname -s)/$(uname -m)" in
  Linux/x86_64|Linux/aarch64) ;;
  *) echo 'Build the guest image on x86_64 or aarch64 Linux.' >&2; exit 1 ;;
esac
warden_binary="${WARDEN_SERVER_BINARY:-$PWD/_output/bin/warden}"
warden_engine="${WARDEN_CONTAINER_ENGINE:-$HOME/.warden/container-engine/tools/docker}"
warden_socket="${DOCKER_HOST:-unix:///run/user/$(id -u)/warden-container-engine/docker.sock}"
warden_tag="${WARDEN_GUEST_IMAGE_TAG:-warden-guest:development}"
[[ "$warden_binary" == /* && -x "$warden_binary" && "$warden_engine" == /* && -x "$warden_engine" ]] || {
  echo 'WARDEN_SERVER_BINARY and WARDEN_CONTAINER_ENGINE must name executable absolute paths.' >&2; exit 1;
}
[[ "$warden_socket" == unix:///* && "$warden_socket" != *$'\n'* ]] || {
  echo 'Use a local rootless Docker Unix socket.' >&2; exit 1;
}
[[ "$warden_tag" =~ ^[a-z0-9][a-z0-9./:_-]*$ ]] || { echo 'Invalid local image tag.' >&2; exit 1; }

warden_evidence=${WARDEN_IMAGE_BUILD_DIR:-"$PWD/_output/cloud-images"}
mkdir -p "$warden_evidence"
warden_stage=$(mktemp -d "$warden_evidence/build.XXXXXX")
chmod 0700 "$warden_stage"
mkdir -m 700 "$warden_stage/client"
engine() {
  env -u DOCKER_CONTEXT -u DOCKER_TLS_VERIFY -u DOCKER_CERT_PATH \
    "$warden_engine" --host "$warden_socket" --config "$warden_stage/client" "$@"
}
[[ "$(engine info --format '{{json .SecurityOptions}}')" == *'"name=rootless"'* ]] || {
  echo 'The selected Docker daemon is not rootless.' >&2; exit 1;
}
[[ "$(engine info --format '{{.CgroupDriver}} {{.CgroupVersion}}')" == 'systemd 2' ]] || {
  echo 'Rootless Docker must use systemd and cgroup v2.' >&2; exit 1;
}

warden_build_id="$(date +%Y%m%d%H%M%S)$$"
warden_slice="wardenimage${warden_build_id}.slice"
warden_anchor="wardenimage${warden_build_id}.service"
warden_network="warden-image-$warden_build_id"
warden_builder="warden-image-$warden_build_id"
warden_base="warden-base:build-$warden_build_id"
warden_base_args=()
if [[ -n "${WARDEN_GUEST_BASE_IMAGE:-}" ]]; then
  [[ "$WARDEN_GUEST_BASE_IMAGE" =~ ^(sha256:|[a-zA-Z0-9][a-zA-Z0-9./:_-]*@sha256:)[a-f0-9]{64}$ ]] || {
    echo 'WARDEN_GUEST_BASE_IMAGE must use a fixed image ID or registry digest.' >&2; exit 1;
  }
  warden_base_args+=(--build-arg "BASE_IMAGE=$WARDEN_GUEST_BASE_IMAGE")
fi
if [[ -n "${WARDEN_DEBIAN_MIRROR:-}" ]]; then
  [[ "$WARDEN_DEBIAN_MIRROR" =~ ^https?://[a-zA-Z0-9.-]+(:[0-9]+)?$ ]] || {
    echo 'WARDEN_DEBIAN_MIRROR must be an HTTP(S) mirror origin.' >&2; exit 1;
  }
  warden_base_args+=(--build-arg "DEBIAN_MIRROR=$WARDEN_DEBIAN_MIRROR")
fi
warden_container_id=''
warden_network_id=''
warden_completed=false
finish() {
  local result=$?
  if [[ "$warden_completed" == true || -n "${WARDEN_IMAGE_ID_OUTPUT:-}" ]]; then
    # These IDs were created by this invocation and contain build data only.
    [[ -z "$warden_container_id" ]] || engine rm -f "$warden_container_id" >/dev/null || true
    [[ -z "$warden_network_id" ]] || engine network rm "$warden_network_id" >/dev/null || true
    systemctl --user stop "$warden_anchor" || true
  else
    printf 'Build incomplete. Retained its container %s and evidence in %s.\n' "$warden_container_id" "$warden_stage" >&2
  fi
  exit "$result"
}
trap finish EXIT

systemd-run --user --unit "$warden_anchor" --slice "$warden_slice" /usr/bin/sleep infinity
systemctl --user set-property --runtime "$warden_slice" MemoryMax=4G CPUQuota=200% TasksMax=512
warden_parent=$(systemctl --user show "$warden_slice" -p ControlGroup --value)
[[ "$(cat "/sys/fs/cgroup$warden_parent/memory.max")" == 4294967296 &&
   "$(cat "/sys/fs/cgroup$warden_parent/pids.max")" == 512 ]] || {
  echo 'The build parent cgroup limits were not applied.' >&2; exit 1;
}
[[ -r "/sys/fs/cgroup$warden_parent/cpu.max" ]] || {
  echo 'The build parent cgroup has no cpu.max. Delegate cpu memory pids to user@'"$(id -u)"'.service and log in again.' >&2; exit 1;
}
read -r warden_cpu_quota warden_cpu_period < "/sys/fs/cgroup$warden_parent/cpu.max"
[[ "$warden_cpu_quota" =~ ^[0-9]+$ && "$warden_cpu_period" =~ ^[0-9]+$ &&
   "$warden_cpu_quota" -eq $((2 * warden_cpu_period)) ]] || {
  echo 'The build parent CPU limit was not applied.' >&2; exit 1;
}
warden_network_id=$(engine network create --label "cn.warden.image-build=$warden_build_id" "$warden_network")
mkdir "$warden_stage/context"
cp deploy/cloud/Dockerfile.guest deploy/cloud/restore-apt-sources.sh "$warden_stage/context/"
cat internal/warden/apt-lock.sh internal/warden/apt-bootstrap.sh > "$warden_stage/context/apt-bootstrap.sh"
DOCKER_BUILDKIT=0 engine build --cgroup-parent "$warden_slice" --network "$warden_network" \
  "${warden_base_args[@]}" --file "$warden_stage/context/Dockerfile.guest" --tag "$warden_base" "$warden_stage/context" > "$warden_stage/base-build.log" 2>&1
warden_container_id=$(engine create --name "$warden_builder" --label "cn.warden.image-build=$warden_build_id" \
  --hostname warden --add-host warden:127.0.1.1 \
  --network "$warden_network" --cgroupns private --cgroup-parent "$warden_slice" --ipc private \
  --cpus 2 --memory 4g --memory-swap 4g --pids-limit 512 \
  --cap-add SYS_ADMIN --cap-add NET_ADMIN --device /dev/fuse --device /dev/net/tun \
  --tmpfs /run --tmpfs /tmp --stop-signal SIGRTMIN+3 --stop-timeout 30 \
  --entrypoint /bin/sh "$warden_base" \
  -ec 'umount /sys/fs/cgroup; mount -t cgroup2 none /sys/fs/cgroup; exec /sbin/init')
engine start "$warden_container_id" >/dev/null
for ((attempt=0; attempt<50; attempt++)); do
  if engine exec "$warden_container_id" sh -c 'systemctl is-active --quiet ssh && systemctl is-active --quiet dbus' >/dev/null 2>&1; then break; fi
  sleep .2
done
engine exec "$warden_container_id" sh -c 'systemctl is-active --quiet ssh && systemctl is-active --quiet dbus'
if [[ -n "${WARDEN_DEBIAN_MIRROR:-}" ]]; then
  engine exec "$warden_container_id" python3 -c \
    'from pathlib import Path; import sys; p=Path("/etc/apt/sources.list.d/debian.sources"); p.write_text(p.read_text().replace("http://deb.debian.org", sys.argv[1]))' \
    "$WARDEN_DEBIAN_MIRROR"
fi
WARDEN_CONFIG="$warden_stage/profile/config.json" "$warden_binary" container-install-script tools > "$warden_stage/install-tools.sh"
WARDEN_CONFIG="$warden_stage/profile/config.json" "$warden_binary" container-install-script services > "$warden_stage/install-services.sh"
# Both generated installers use Bash, including the shared APT functions.
for step in tools services; do
  engine exec --interactive --user warden --workdir /home/warden "$warden_container_id" bash -l \
    < "$warden_stage/install-$step.sh" > "$warden_stage/$step.log" 2>&1
done
# The host copies its current container helper at startup. Do not freeze
# another copy of the build machine's server into the saved image.

# No StartScript or account login is run while constructing this image.
engine exec --interactive "$warden_container_id" sh -s > "$warden_stage/identity-cleanup.log" 2>&1 <<'GUEST'
set -eu
test ! -e /etc/workbench/browser-control.json
test ! -e /home/warden/.config/workbench/browser-password
test ! -e /home/warden/.claude/.credentials.json
test ! -e /home/warden/.claude.json
test ! -e /home/warden/.warden/account.json
sh /usr/local/lib/warden-image-restore-sources
systemctl stop ssh
# systemctl stop exits 5 when a unit is not loaded; only that status is
# ignored (#1596).
systemctl stop audio-output.socket audio-output.service || [ $? -eq 5 ]
systemctl stop systemd-journald@warden.service systemd-journald@warden.socket systemd-journald-dev-log@warden.socket 2>/dev/null || true
systemctl stop systemd-journald.service systemd-journald.socket systemd-journald-dev-log.socket systemd-journald-audit.socket 2>/dev/null || true
if systemctl is-active --quiet ssh audio-output.socket audio-output.service systemd-journald@warden.service; then exit 1; fi
rm -f /etc/ssh/ssh_host_* /etc/ssh/warden_authorized_keys
rm -rf /home/warden/.cache/warden/downloads /home/warden/.cache/mise /home/warden/.npm /home/warden/.config/code-server /home/warden/.config/pulse
rm -rf /var/lib/apt/lists/* /var/cache/apt/archives/* /var/log/journal/* /run/log/journal/*
find /var/log -type f -exec truncate -s 0 {} +
rm -f /var/lib/dbus/machine-id
: > /etc/machine-id
GUEST
engine stop "$warden_container_id" >/dev/null
engine commit --change 'ENTRYPOINT []' --change 'CMD ["/sbin/init"]' --change 'STOPSIGNAL SIGRTMIN+3' \
  "$warden_container_id" "$warden_tag" > "$warden_stage/image-id"
warden_image_id=$(cat "$warden_stage/image-id")
[[ "$warden_image_id" =~ ^sha256:[a-f0-9]{64}$ ]] || { echo 'Invalid committed image identity.' >&2; exit 1; }
engine run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges \
  --cgroup-parent "$warden_slice" --cpus 1 --memory 256m --pids-limit 64 --entrypoint /bin/sh "$warden_image_id" -ec \
  'test ! -s /etc/machine-id; test ! -e /var/lib/dbus/machine-id; test ! -L /var/lib/dbus/machine-id; test -z "$(find /etc/ssh -maxdepth 1 -name "ssh_host_*" -print -quit)"; test ! -e /etc/ssh/warden_authorized_keys; test ! -e /etc/workbench/browser-control.json; test ! -e /home/warden/.config/workbench/browser-password; test ! -e /home/warden/.claude/.credentials.json; test ! -e /home/warden/.warden; test ! -e /home/warden/.config/workbench/code-server.yaml; test ! -e /home/warden/.config/pulse/cookie; test ! -e /etc/systemd/system/warden-memory.service; test ! -e /usr/local/lib/warden-runtime; test ! -e /usr/local/lib/container-runtime; test -s /usr/local/lib/browser-agent.mjs; grep -qx "URIs: http://deb.debian.org/debian" /etc/apt/sources.list.d/debian.sources; grep -qx "URIs: http://deb.debian.org/debian-security" /etc/apt/sources.list.d/debian.sources; test "$(grep -c "^URIs:" /etc/apt/sources.list.d/debian.sources)" = 2; printf "image identity and software source checks passed\n"' \
  > "$warden_stage/image-check.log"
if [[ -n "${WARDEN_IMAGE_ID_OUTPUT:-}" ]]; then
  cp "$warden_stage/image-id" "$WARDEN_IMAGE_ID_OUTPUT"
else
  engine save --output "$warden_stage/warden-guest.tar" "$warden_image_id"
  (cd "$warden_stage" && sha256sum warden-guest.tar > SHA256SUMS)
fi
warden_completed=true
printf 'Built %s\nImage ID: %s\nArtifacts: %s\n' "$warden_tag" "$(cat "$warden_stage/image-id")" "$warden_stage"
