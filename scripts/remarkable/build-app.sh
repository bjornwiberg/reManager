#!/usr/bin/env bash
# Builds veManager's AppLoad app directory from source with only Go and Qt's rcc: what the Vellum recipe's build() runs in its toolchain
# image. The generated QML modules (remarkable/qml/lib, from gen-qml-lib.sh) and the icon (remarkable/app/icon.png, from icon.mvg) are
# committed, so neither Node nor ImageMagick is needed; test-qml.sh checks they are current.
#
#   VERSION=1.1.1 scripts/remarkable/build-app.sh <out> <arch> [rcc]     arch: arm64 (Paper Pro) or arm (rM1, rM2); rcc defaults to rcc
#
# Writes <out>/vemanager/{manifest.json,icon.png,resources.rcc,backend/entry}, the directory installed as exthome/appload/vemanager.
set -euo pipefail
cd "$(dirname "$0")/../.."

out=$1
arch=$2
rcc=${3:-rcc}
mkdir -p "$out"
out=$(cd "$out" && pwd)
app="$out/vemanager"
rm -rf "$app"
mkdir -p "$app/backend"

[ -d third_party/wails-v3 ] || scripts/prepare-wails-fork.sh
scripts/remarkable/build-backend.sh "$app/backend/entry" "$arch"
cp remarkable/app/manifest.json "$app/manifest.json"
cp remarkable/app/icon.png "$app/icon.png"
scripts/remarkable/write-qrc.sh "$PWD/remarkable" > "$out/resources.qrc"
"$rcc" --binary -o "$app/resources.rcc" "$out/resources.qrc"
rm -f "$out/resources.qrc"
echo "built $app"
