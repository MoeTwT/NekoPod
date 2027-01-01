#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
archive="NekoPod-Enhanced-$(cat VERSION)-x86_64.tar.gz"
(cd dist && sha256sum -c "$archive.sha256")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
tar --no-same-owner -xzf "dist/$archive" -C "$tmp"
for side in guest host; do diff -u "build/vm/$side.lock" "$tmp/$side-packages"; done
test -s "$tmp/linux"
test -s "$tmp/bios/bios-256k.bin"
"$tmp/bin/ld-musl-x86_64.so.1" --library-path "$tmp/lib" "$tmp/bin/qemu-system-x86_64" --version
gzip -dc "$tmp/initrd.gz" | cpio -it --quiet > "$tmp/files"
for path in init guest nekopod helper usr/bin/podman etc/containers/seccomp.json; do
    grep -Fxq "$path" "$tmp/files" || grep -Fxq "./$path" "$tmp/files"
done
if grep -E '(^|/)(\.env|\.git|\.ssh|auth\.json|[^/]+\.key|[^/]+\.raw|resolv\.conf|hosts)$' "$tmp/files"; then exit 1; fi
