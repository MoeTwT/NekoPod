#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p dist .work
source_dir=$(mktemp -d "$PWD/.work/source.XXXXXX")
trap 'rm -rf "$source_dir"' EXIT
cp -r go.mod go.sum cmd internal "$source_dir/"
go mod vendor -o "$source_dir/vendor"
build/podman build --pull=missing -t localhost/nekopod-builder:go -f build/Containerfile build
build/podman run --network none --rm -v "$source_dir:/src:ro,Z" -v "$PWD/dist:/out:Z" -v nekopod-gocache:/root/.cache/go localhost/nekopod-builder:go sh -ec '
 go test ./...
 for pkg in ./cmd/*; do test -f "$pkg/main.go" || continue; go build -ldflags="-s -w" -o "/out/${pkg##*/}" "$pkg"; done'
tar --owner=0 --group=0 --mtime=@0 -cf dist/probe.tar -C dist probe
