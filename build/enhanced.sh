#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
test -x dist/helper || build/compile.sh
mkdir -p .work/kvm dist
src=.work/kvm/alpine.tar.gz
test -e "$src" || curl -fSL --retry 3 'https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/x86_64/alpine-minirootfs-3.25.1-x86_64.tar.gz' -o "$src"
echo "b1382140c8e6c1b83d2aa7a1e2f1ea96d049110e9e75f79ea64af63ec0fa5a53  $src" | sha256sum -c -
cp build/vm/Containerfile .work/kvm/
build/podman build -t localhost/nekopod-vm:dev .work/kvm
out=$(mktemp -d "$PWD/.work/vm.XXXXXXXX")
trap 'rm -rf "$out"' EXIT
build/podman run --rm --network none -v "$PWD/build/vm:/vm:ro,Z" -v "$PWD/dist:/app:ro,Z" -v "$out:/out:Z" localhost/nekopod-vm:dev /bin/sh /vm/assemble
for side in host guest; do
    diff -u "build/vm/$side.lock" "$out/$side-packages"
done
archive="NekoPod-Enhanced-$(cat VERSION)-x86_64.tar.gz"
tar --owner=0 --group=0 --numeric-owner --sort=name -C "$out" -czf "dist/$archive" .
(cd dist && sha256sum "$archive" > "$archive.sha256" && cat "$archive.sha256")
