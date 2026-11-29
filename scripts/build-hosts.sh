#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
go=${GO:-go}
out=${OUT:-dist}
mkdir -p "$out"
export CGO_ENABLED=0
for arch in amd64 arm64; do
    GOOS=linux GOARCH=$arch "$go" build -buildvcs=false -trimpath -ldflags="-s -w" -o "$out/familiar-linux-$arch" ./cmd/familiar
done
GOOS=windows GOARCH=amd64 "$go" build -buildvcs=false -trimpath -ldflags="-s -w -H windowsgui" -o "$out/Familiar.exe" ./cmd/familiar
GOOS=windows GOARCH=amd64 "$go" build -buildvcs=false -trimpath -ldflags="-s -w" -o "$out/familiar-cli.exe" ./cmd/familiar
