#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
dest="$PWD/dist"
mkdir -p "$dest"
cd tools/mcp
go mod verify
go test ./...
for pair in linux/amd64 linux/arm64 darwin/arm64 darwin/amd64 windows/amd64; do
 os=${pair%/*}
 arch=${pair#*/}
 name=nekopod-mcp
 [[ $os != windows ]] || name+=.exe
 CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$dest/$name" .
 if [[ $os == windows ]];then
    (cd "$dest" && zip -q -X -j "nekopod-mcp-$os-$arch.zip" "$name")
 else
    tar --mtime=@0 --owner=0 --group=0 -czf "$dest/nekopod-mcp-$os-$arch.tar.gz" -C "$dest" "$name"
 fi
done
CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$dest/nekopod-mcp" .
(cd "$dest" && sha256sum nekopod-mcp-*.tar.gz nekopod-mcp-*.zip > MCP-SHA256SUMS)
