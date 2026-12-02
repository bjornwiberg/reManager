#!/usr/bin/env bash
# Builds vemanager's .apk locally, for sideloading (vellum add --allow-untrusted) and the install tests. It does what the Vellum
# repository's vbuild does in essence: sources packaging/vellum/vemanager/VELBUILD, runs its package() on the app directory
# scripts/remarkable/package.sh built (where the recipe's build() would have built it), and packs the result with apk-tools 3 (apk mkpkg), the apk Vellum itself uses. Unsigned.
# (Alpine's abuild refuses packages that install under /home, which every Vellum package does.)
#   scripts/remarkable/build-apk.sh [dir] [carch]   dir: package.sh's out (build/remarkable); carch: aarch64 (default) or armv7, matching
#                                                   the arch package.sh built for
set -euo pipefail
cd "$(dirname "$0")/../.."
dir=$(cd "${1:-build/remarkable}" && pwd)
carch=${2:-aarch64}
[ -f "$dir/vemanager/backend/entry" ] || { echo "no $dir/vemanager: run scripts/remarkable/package.sh first" >&2; exit 1; }

docker run --rm --name "vemanager-apk-$$" -e CARCH="$carch" -v "$dir:/out" -v "$PWD/packaging/vellum/vemanager/VELBUILD:/VELBUILD:ro" alpine:3 sh -ec '
	apk --version | grep -q "^apk-tools 3" || { echo "needs apk-tools 3"; exit 1; }
	srcdir=/build/src pkgdir=/build/pkg
	mkdir -p "$srcdir" "$pkgdir"
	. /VELBUILD
	# The recipe'"'"'s build() leaves the app in $builddir/build/vemanager; here package.sh built it.
	builddir=/build/b
	mkdir -p "$builddir/build" && cp -R /out/vemanager "$builddir/build/vemanager"
	package
	scripts=""
	if command -v postdeinstall >/dev/null 2>&1; then
		# The function as written in the recipe (busybox sh'"'"'s type does not print a function'"'"'s body), then a call to it.
		{ echo "#!/bin/sh"; sed -n "/^postdeinstall() {/,/^}/p" /VELBUILD; echo "postdeinstall"; } > /build/post-deinstall
		grep -q "^postdeinstall() {" /build/post-deinstall || { echo "no postdeinstall body in the recipe"; exit 1; }
		scripts="--script post-deinstall:/build/post-deinstall"
	fi
	apk mkpkg --info "name:$pkgname" --info "version:$pkgver-r$pkgrel" --info "arch:$CARCH" --info "description:$pkgdesc" \
		--info "license:$license" --info "url:$url" --info "origin:$pkgname" --info "depends:$depends" $scripts \
		--files "$pkgdir" --output "/out/$pkgname-$pkgver-r$pkgrel-$CARCH.apk"
	apk adbdump "/out/$pkgname-$pkgver-r$pkgrel-$CARCH.apk" | grep -E "^  (name|version|arch|depends):"'
ls "$dir"/vemanager-*.apk
