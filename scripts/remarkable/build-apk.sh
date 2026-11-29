#!/usr/bin/env bash
# Builds remanager-appload's .apk locally, for sideloading (vellum add --allow-untrusted) and the install tests. It does what the Vellum
# repository's vbuild does in essence: sources packaging/vellum/remanager-appload/VELBUILD, runs its package() on the tarball
# scripts/remarkable/package.sh built, and packs the result with apk-tools 3 (apk mkpkg), the apk Vellum itself uses. Unsigned.
# (Alpine's abuild refuses packages that install under /home, which every Vellum package does.)
#   scripts/remarkable/build-apk.sh [dir] [carch]   dir: where package.sh put its tarball (build/remarkable); carch: aarch64 (default) or armv7
set -euo pipefail
cd "$(dirname "$0")/../.."
dir=$(cd "${1:-build/remarkable}" && pwd)
carch=${2:-aarch64}
[ -f "$dir/remanager-appload-$carch.tar.gz" ] || { echo "no $dir/remanager-appload-$carch.tar.gz: run scripts/remarkable/package.sh first" >&2; exit 1; }

docker run --rm --name "remanager-apk-$$" -e CARCH="$carch" -v "$dir:/out" -v "$PWD/packaging/vellum/remanager-appload/VELBUILD:/VELBUILD:ro" alpine:3 sh -ec '
	apk --version | grep -q "^apk-tools 3" || { echo "needs apk-tools 3"; exit 1; }
	srcdir=/build/src pkgdir=/build/pkg
	mkdir -p "$srcdir" "$pkgdir"
	. /VELBUILD
	# The recipe unpacks the release tarball it downloaded; here the one package.sh built.
	tar -xzf "/out/remanager-appload-$CARCH.tar.gz" -C "$srcdir"
	package
	scripts=""
	if command -v postdeinstall >/dev/null 2>&1; then
		{ echo "#!/bin/sh"; type postdeinstall | tail -n +2; echo "postdeinstall"; } > /build/post-deinstall
		scripts="--script post-deinstall:/build/post-deinstall"
	fi
	apk mkpkg --info "name:$pkgname" --info "version:$pkgver-r$pkgrel" --info "arch:$CARCH" --info "description:$pkgdesc" \
		--info "license:$license" --info "url:$url" --info "origin:$pkgname" --info "depends:$depends" $scripts \
		--files "$pkgdir" --output "/out/$pkgname-$pkgver-r$pkgrel-$CARCH.apk"
	apk adbdump "/out/$pkgname-$pkgver-r$pkgrel-$CARCH.apk" | grep -E "^  (name|version|arch|depends):"'
ls "$dir"/remanager-appload-*.apk
