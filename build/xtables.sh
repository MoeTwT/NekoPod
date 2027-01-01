#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p .work dist
archive=.work/iptables.tar.bz2
test -e "$archive" || curl -fsSL --retry 3 https://www.netfilter.org/projects/iptables/files/iptables-1.8.3.tar.bz2 -o "$archive"
echo "a23cac034181206b4545f4e7e730e76e08b5f3dd78771ba9645a6756de9cdd80  $archive" | sha256sum -c -
src=$(mktemp -d "$PWD/.work/xt.XXXXXX")
trap 'rm -rf "$src"' EXIT
tar xjf "$archive" --strip-components=1 -C "$src"
sed 's/@libxtables_vmajor@/12/g' "$src/include/xtables-version.h.in" >"$src/include/xtables-version.h"
build/podman run --network none --rm -v "$src:/src:ro,Z" -v "$PWD/dist:/out:Z" localhost/nekopod-builder:go sh -ec '
for module in comment mark; do
 gcc -Werror -DXTABLES_INTERNAL -D_INIT=libxt_${module}_init -Os -shared -nostartfiles -fPIC -Iinclude -o /out/libxt_$module.so extensions/libxt_$module.c
done'
cp "$src/COPYING" dist/iptables.COPYING
tar --owner=0 --group=0 --mtime=@0 -cf dist/xt.tar -C dist libxt_comment.so libxt_mark.so
