#!/usr/bin/env bash
# Runs the Vellum recipe's build() and package() the way Vellum's vbuild does in essence: in the recipe's image, on the source archive,
# for one architecture. Without an archive it makes one from HEAD (git archive, as GitHub's archive of a tag). Checks the result's layout.
#
#   scripts/remarkable/vbuild-local.sh [aarch64|armv7] [source.tar.gz]
set -euo pipefail
cd "$(dirname "$0")/../.."

carch=${1:-aarch64}
recipe=packaging/vellum/vemanager/VELBUILD
pkgver=$(sed -n 's/^pkgver=//p' "$recipe")
# The recipe names its image with image="…" or an image() function of $CARCH.
image=$(CARCH="$carch" bash -c '. "$1"; if declare -F image >/dev/null; then image; else echo "$image"; fi' _ "$recipe")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
if [ -n "${2:-}" ]; then
	cp "$2" "$work/source.tar.gz"
else
	git archive --prefix="veManager-appload-v$pkgver/" HEAD | gzip > "$work/source.tar.gz"
fi

docker run --rm --platform linux/amd64 -e CARCH="$carch" -v "$work:/w" -v "$PWD/$recipe:/VELBUILD:ro" "$image" bash -ec '
	# The build runs in the container'"'"'s own filesystem, as in vbuild; a folder shared with macOS rejects some permission changes.
	srcdir=/build/src pkgdir=/build/pkg
	mkdir -p "$srcdir" "$pkgdir"
	tar -xzf /w/source.tar.gz -C "$srcdir"
	. /VELBUILD
	build >/w/build.log 2>&1 || { tail -40 /w/build.log; exit 1; }
	package
	cd "$pkgdir" && find . -type f | sort
	cp -R "$pkgdir" /w/pkg
'
# Keep the result, check the backend's architecture, and load the resources.rcc (made by the image's Qt) as AppLoad on the tablet's Qt
# would (remarkable/tools/rccload).
out=build/vbuild-$carch
rm -rf "$out" && mkdir -p "$out" && cp -R "$work/pkg/." "$out/"
app="$out/home/root/xovi/exthome/appload/vemanager"
file "$app/backend/entry"
docker build -q -t vemanager-qml-test remarkable/tools >/dev/null
docker run --rm -v "$PWD/$app:/app:ro" -v "$PWD/remarkable:/src/remarkable:ro" vemanager-qml-test sh -ec '
	rccload /app/resources.rcc "$(sed -n "s/.*\"entry\": *\"\([^\"]*\)\".*/\1/p" /app/manifest.json)" /src/remarkable/tests/mocks 2>&1 | grep -v -i dbus'
echo "built $out"
