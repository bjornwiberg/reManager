#!/usr/bin/env bash
# Builds remanager-appload's .apk locally, for sideloading (vellum add --allow-untrusted) and the install tests. It does what the Vellum
# repository's vbuild does in essence: sources packaging/vellum/remanager-appload/VELBUILD, runs its package() on the tarball
# scripts/remarkable/package.sh built, and packs the result with apk-tools 3 (apk mkpkg), the apk Vellum itself uses. Unsigned.
# (Alpine's abuild refuses packages that install under /home, which every Vellum package does.)
#   scripts/remarkable/build-apk.sh [dir]      dir: where package.sh put remanager-appload-aarch64.tar.gz (build/remarkable)
set -euo pipefail
cd "$(dirname "$0")/../.."
dir=$(cd "${1:-build/remarkable}" && pwd)
[ -f "$dir/remanager-appload-aarch64.tar.gz" ] || { echo "no $dir/remanager-appload-aarch64.tar.gz: run scripts/remarkable/package.sh first" >&2; exit 1; }

docker run --rm --name "remanager-apk-$$" -v "$dir:/out" -v "$PWD/packaging/vellum/remanager-appload/VELBUILD:/VELBUILD:ro" alpine:3 sh -ec '
	apk --version | grep -q "^apk-tools 3" || { echo "needs apk-tools 3"; exit 1; }
	srcdir=/build/src pkgdir=/build/pkg
	mkdir -p "$srcdir" "$pkgdir"
	tar -xzf /out/remanager-appload-aarch64.tar.gz -C "$srcdir"
	. /VELBUILD
	package
	scripts=""
	if command -v postdeinstall >/dev/null 2>&1; then
		{ echo "#!/bin/sh"; type postdeinstall | tail -n +2; echo "postdeinstall"; } > /build/post-deinstall
		scripts="--script post-deinstall:/build/post-deinstall"
	fi
	apk mkpkg --info "name:$pkgname" --info "version:$pkgver-r$pkgrel" --info "arch:$arch" --info "description:$pkgdesc" \
		--info "license:$license" --info "url:$url" --info "origin:$pkgname" --info "depends:$depends" $scripts \
		--files "$pkgdir" --output "/out/$pkgname-$pkgver-r$pkgrel.apk"
	apk adbdump "/out/$pkgname-$pkgver-r$pkgrel.apk" | head -14'
ls "$dir"/remanager-appload-*.apk
