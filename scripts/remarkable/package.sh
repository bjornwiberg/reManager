#!/usr/bin/env bash
# Builds veManager's AppLoad app directory for the reMarkable:
#
#   <out>/vemanager/manifest.json    AppLoad manifest (remarkable/app/manifest.json)
#   <out>/vemanager/icon.png         veManager's icon (remarkable/app/icon.mvg), greyscale for e-ink
#   <out>/vemanager/resources.rcc    the QML frontend (remarkable/qml), compiled with Qt's rcc
#   <out>/vemanager/backend/entry    the backend (scripts/remarkable/build-backend.sh)
#
# and <out>/vemanager-<arch>.tar.gz of it, the source the Vellum recipe installs. On the tablet the directory goes to
# /home/root/xovi/exthome/appload/vemanager/.
#
#   scripts/remarkable/package.sh [out] [arch]       out defaults to build/remarkable, arch to arm64 (Paper Pro; arm for rM1/rM2)
set -euo pipefail
cd "$(dirname "$0")/../.."

out=${1:-build/remarkable}
arch=${2:-arm64}
mkdir -p "$out"
out=$(cd "$out" && pwd)
app="$out/vemanager"
rm -rf "$app"
mkdir -p "$app/backend"

scripts/remarkable/gen-qml-lib.sh >/dev/null
scripts/remarkable/build-backend.sh "$app/backend/entry" "$arch"
cp remarkable/app/manifest.json "$app/manifest.json"

# The QML, its JavaScript and the generated modules, listed in a .qrc under the prefix the manifest's entry is relative to.
qrc="$out/resources.qrc"
{
	echo '<!DOCTYPE RCC><RCC version="1.0"><qresource prefix="/">'
	# rcc resolves paths from the .qrc's own directory, so each file is named by its path in the container, aliased to its resource path.
	(cd remarkable && find qml -type f \( -name '*.qml' -o -name '*.mjs' -o -name 'qmldir' \) | LC_ALL=C sort | sed 's|.*|<file alias="&">/src/remarkable/&</file>|')
	# The package's own README, which its details show while the catalog does not list it (sideloaded).
	echo '<file alias="README.md">/src/remarkable/README.md</file>'
	echo '</qresource></RCC>'
} > "$qrc"
# rcc and ImageMagick come from the QML test image (remarkable/tools/Dockerfile).
docker build -q -t vemanager-qml-test remarkable/tools >/dev/null
docker run --rm --name "vemanager-package-$$" -v "$PWD:/src:ro" -v "$out:/out" -w /src/remarkable vemanager-qml-test sh -ec '
	rcc --binary -o /out/vemanager/resources.rcc /out/resources.qrc
	grep -v "^#" /src/remarkable/app/icon.mvg > /tmp/icon.mvg && magick -size 256x256 xc:white -draw @/tmp/icon.mvg -colorspace Gray /out/vemanager/icon.png
	# Load it as AppLoad will (tools/rccload): registered under a random prefix, entry from the manifest.
	rccload /out/vemanager/resources.rcc "$(sed -n "s/.*\"entry\": *\"\([^\"]*\)\".*/\1/p" /src/remarkable/app/manifest.json)" /src/remarkable/tests/mocks 2>&1 | grep -v -i dbus'
rm -f "$qrc"

tarball="$out/vemanager-$( [ "$arch" = arm ] && echo armv7 || echo aarch64 ).tar.gz"
# COPYFILE_DISABLE keeps macOS tar from adding AppleDouble "._" files, which would land in the app directory on the tablet.
COPYFILE_DISABLE=1 tar -C "$out" -czf "$tarball" --exclude "._*" vemanager
echo "built $app and $tarball"
