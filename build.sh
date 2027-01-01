#!/usr/bin/env bash
set -euo pipefail
export CGO_ENABLED=0 GOTOOLCHAIN=local
out=${1:-dist}
for target in linux-arm64 windows-amd64 linux-amd64 windows-arm64 darwin-arm64; do
    export GOOS=${target%-*} GOARCH=${target#*-}
    exe=wg-vanity
    if [[ "$GOOS" == windows ]]; then exe=wg-vanity.exe; fi
    mkdir -p "$out/$target"
    echo "Building $target"
    go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w -X main.appVersion=846a5c9-fast.10" -o "$out/$target/$exe" .
    go version -m "$out/$target/$exe" | head -n 25
done
