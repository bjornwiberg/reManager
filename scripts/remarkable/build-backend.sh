#!/usr/bin/env bash
# Builds the on-device backend (AppLoad's backend/entry) for the reMarkable: a static Go binary, no cgo.
#
#   scripts/remarkable/build-backend.sh [out] [arch]
#
# out defaults to build/remarkable/backend/entry; arch is arm64 (Paper Pro, the default) or arm (rM1 and rM2, armv7).
# Needs the patched Wails tree: run scripts/prepare-wails-fork.sh first.
set -euo pipefail
cd "$(dirname "$0")/../.."

out=${1:-build/remarkable/backend/entry}
arch=${2:-arm64}
version=${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}

mkdir -p "$(dirname "$out")"
env GOOS=linux GOARCH="$arch" GOARM=7 CGO_ENABLED=0 \
	go build -tags server,remarkable,production -trimpath -buildvcs=false \
	-ldflags "-s -w -X main.version=$version" -o "$out" .
echo "built $out ($arch, $version)"
