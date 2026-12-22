#!/usr/bin/env bash
# Inputs: trusted Linux Warden build, the verified guest build directory, Docker archives.
set -euo pipefail
cd "$(dirname "$0")/../.."
: "${WARDEN_SERVER_BINARY:?Specify the Linux Warden binary}"
: "${WARDEN_GUEST_BUILD:?Specify the build-guest.sh output directory}"
: "${WARDEN_DOCKER_DOWNLOADS:?Specify the directory containing the two pinned Docker archives}"
arch="${WARDEN_CLOUD_ARCH:-amd64}"
case "$arch" in
  amd64) elf_machine=3e00; core="_output/linux-deps/mihomo" ;;
  arm64) elf_machine=b700; core="_output/linux-deps/arm64/mihomo" ;;
  *) echo "WARDEN_CLOUD_ARCH must be amd64 or arm64" >&2; exit 2 ;;
esac
check_arch() {
  local header
  header=$(od -An -tx1 -N 20 "$1" | tr -d ' \n\r\t')
  if [[ ${#header} -ne 40 || "${header:0:12}" != 7f454c460201 || "${header:36:4}" != "$elf_machine" ]]; then
    printf 'Expected a linux/%s ELF binary: %s\n' "$arch" "$1" >&2
    exit 1
  fi
}
check_arch "$WARDEN_SERVER_BINARY"
target="${WARDEN_KIT_OUTPUT:-$PWD/_output/cloud-kit}"
mkdir -p "$target"
stage=$(mktemp -d "$target/kit.XXXXXX")
trap 'rm -rf "$stage"' EXIT
(cd "$WARDEN_GUEST_BUILD"; shasum -a 256 -c SHA256SUMS)
grep -Exq 'sha256:[a-f0-9]{64}' "$WARDEN_GUEST_BUILD/image-id"
image_config=$(tar -xOf "$WARDEN_GUEST_BUILD/warden-guest.tar" manifest.json |
  node -e 'process.stdout.write(JSON.parse(require("node:fs").readFileSync(0,"utf8"))[0].Config)')
image_platform=$(tar -xOf "$WARDEN_GUEST_BUILD/warden-guest.tar" "$image_config" |
  node -e 'const data=JSON.parse(require("node:fs").readFileSync(0,"utf8")); process.stdout.write(data.os+"/"+data.architecture)')
if [[ "$image_platform" != "linux/$arch" ]]; then
  printf 'Expected a linux/%s guest image\n' "$arch" >&2
  exit 1
fi
cp "$WARDEN_GUEST_BUILD/image-id" "$stage/"
zstd -q -T2 -4 "$WARDEN_GUEST_BUILD/warden-guest.tar" -o "$stage/guest.tar.zst"
cp "$WARDEN_SERVER_BINARY" "$stage/warden"
bash scripts/fetch-linux-proxy-core.sh --arch "$arch"
check_arch "$core"
cp "$core" "$stage/"
cp deploy/cloud/*.service "$stage/"
archives=()
pins=$(node -e 'for(const a of require("./deploy/cloud/runtime-artifacts.json").artifacts[process.argv[1]]) console.log(a.sha256,a.file)' "$arch")
while read -r digest archive; do
  cp "$WARDEN_DOCKER_DOWNLOADS/$archive" "$stage/"
  (cd "$stage"; printf '%s  %s\n' "$digest" "$archive" | shasum -a 256 -c -)
  archives+=("$archive")
done <<< "$pins"
name="cloud-linux-$arch.tar"
COPYFILE_DISABLE=1 tar -cf "$stage/$name" -C "$stage" warden mihomo warden-container-engine.service warden-server.service image-id guest.tar.zst "${archives[@]}"
shasum -a 256 "$stage/$name" | cut -d' ' -f1 > "$stage/$name.sha256"
mv "$stage/$name" "$stage/$name.sha256" "$target/"
