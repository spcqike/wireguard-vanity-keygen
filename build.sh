#!/bin/sh
set -eu
cd "$(dirname "$0")"
export CGO_ENABLED=0 GOARCH=amd64
mkdir -p dist
for target in windows linux; do
    suffix=
    if [ "$target" = windows ]; then suffix=.exe; fi
    GOOS="$target" go build -mod=readonly -trimpath -buildvcs=false \
        -tags=wgpu_nodx12,wgpu_nogles,wgpu_nosoftware \
        -ldflags="-s -w -X main.appVersion=8bc503b-hybrid.1" \
        -o "dist/wg-vanity-hybrid$suffix" .
done
