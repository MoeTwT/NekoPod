#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
(cd dist && sha256sum -c SHA256SUMS)
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
tar xf "dist/NekoPod-$(cat VERSION)-x86_64.spk" -C "$dir"
cd "$dir"
grep -Fx 'package="NekoPod"' INFO
grep -Fx "checksum=\"$(md5sum package.tgz|cut -d' ' -f1)\"" INFO
grep -F '"run-as":"package"' conf/privilege
for f in scripts/*;do test -x "$f"; sh -n "$f"; done
tar xzf package.tgz
test -x ui/api.cgi
test ! -e ui/style.css
test -e ui/images/icon_72.png
test -f ui/index.html
(cd share && sha256sum -c NekoPod-engine.tar.gz.sha256)
tar xzf share/NekoPod-engine.tar.gz
for f in helper prepare install nekopod rt/usr/local/bin/{crun,podman,iptables} rt/usr/local/lib/podman/{conmon,netavark,aardvark-dns};do test -x "$f"; done
for f in install prepare remove nekopod;do sh -n "$f"; done
! find . -name '.env' -o -name '*.key' -o -name '*.log' -o -name '.git' | grep .
