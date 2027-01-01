#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
export LC_ALL=C TZ=UTC
version=$(cat VERSION)
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+-[0-9]{4}$ ]]
n=${version##*-}
umask 022
mkdir -p dist .work
build/compile.sh
build/runtime.sh
(cd web && npm ci --no-fund --no-audit && npm run build)
tmp=$(mktemp -d "$PWD/.work/spk.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
out="$tmp/spk"
root="$tmp/pkg"
mkdir -p "$out"/{conf,scripts} "$root"/{share,ui/images}
cp -r web/dist/. "$root/ui/"
install -m755 dist/cgi "$root/ui/api.cgi"
cp dist/NekoPod-engine.tar.gz* "$root/share/"
sed "s/@BUILD@/$n/g" package/config > "$root/ui/config"
sed "s/@BUILD@/$n/g" package/desktop.js > "$root/ui/desktop-$n.js"
image=magick; command -v magick >/dev/null || image=convert
for size in 16 24 32 48 64 72 128 256; do
 "$image" -background none web/src/logo.svg -resize "${size}x$size" -strip "PNG32:$root/ui/images/icon_$size.png"
done
cp "$root/ui/images/icon_72.png" "$out/PACKAGE_ICON.PNG"
cp "$root/ui/images/icon_256.png" "$out/PACKAGE_ICON_256.PNG"
echo '{"defaults":{"run-as":"package"}}' > "$out/conf/privilege"
for f in preinst postinst preuninst postuninst preupgrade postupgrade; do printf '#!/bin/sh\nexit 0\n' > "$out/scripts/$f"; done
cp package/scripts/start-stop-status "$out/scripts/"
chmod 755 "$out/scripts/"*
pack=(tar --format=gnu --mtime="@$((1798761600+10#$n))" --sort=name --owner=0 --group=0 --numeric-owner)
"${pack[@]}" -czf "$out/package.tgz" -C "$root" ui share
cat >"$out/INFO" <<INFO
package="NekoPod"
version="$version"
displayname="NekoPod"
maintainer="MoeTwT"
description="Podman for DSM · 预览版。首次使用需管理员初始化本地引擎。"
arch="x86_64"
os_min_ver="7.3-81100"
dsmuidir="ui"
dsmappname="MoeTwT.NekoPod.Application"
startable="yes"
thirdparty="yes"
checksum="$(md5sum "$out/package.tgz" | cut -d' ' -f1)"
INFO
spk="NekoPod-$version-x86_64.spk"
"${pack[@]}" -cf "dist/$spk" -C "$out" INFO PACKAGE_ICON.PNG PACKAGE_ICON_256.PNG conf scripts package.tgz
cp "dist/$spk" dist/NekoPod-x86_64.spk
(cd dist && sha256sum "$spk" NekoPod-x86_64.spk NekoPod-engine.tar.gz > SHA256SUMS && cat SHA256SUMS)
