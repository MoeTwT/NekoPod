#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p .work dist
file=.work/podman-linux-amd64.tar.gz
version=v5.8.11
digest=52803062a9669ac11c2ab4666bc9ec84c53b940e0228c8a651ecf9926ec16486
if [ ! -e "$file" ]; then
 curl -fL --retry 3 "https://github.com/mgoltzsche/podman-static/releases/download/$version/podman-linux-amd64.tar.gz" -o "$file.tmp"
 mv "$file.tmp" "$file"
fi
echo "$digest  $file" | sha256sum -c -
build/xtables.sh
out=$(mktemp -d "$PWD/.work/runtime.XXXXXX")
trap 'rm -rf "$out"' EXIT
mkdir -p "$out/rt/xtables"
tar xzf "$file" -C "$out/rt" --strip-components=1 podman-linux-amd64/usr/local/bin podman-linux-amd64/usr/local/lib/podman podman-linux-amd64/etc/containers podman-linux-amd64/README.md
cp dist/libxt_{comment,mark}.so "$out/rt/xtables/"
cp dist/iptables.COPYING "$out/rt/"
for prog in iptables ip6tables; do install -m755 runtime/xtables "$out/rt/usr/local/bin/$prog"; done
cp runtime/{prepare,nekopod,nekopod.apparmor,install,remove} dist/helper "$out/"
tar --sort=name --owner=0 --group=0 --numeric-owner --mtime=@0 -czf dist/NekoPod-engine.tar.gz -C "$out" .
(cd dist && sha256sum NekoPod-engine.tar.gz > NekoPod-engine.tar.gz.sha256)
