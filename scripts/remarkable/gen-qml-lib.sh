#!/usr/bin/env bash
# Generates the QML frontend's logic modules from the desktop frontend's TypeScript (frontend/src/lib), so both frontends share one
# implementation and the desktop's vitest suite keeps covering it. Each becomes a self-contained ES module that QML imports:
#   import "lib/search.mjs" as Search
# The output (remarkable/qml/lib/*.mjs) is generated, not committed. Needs frontend/node_modules (npm ci in frontend/).
set -euo pipefail
cd "$(dirname "$0")/../.."

esbuild=frontend/node_modules/.bin/esbuild
out=remarkable/qml/lib
mkdir -p "$out"
# operations.ts is left out: it subscribes to Wails events, which the QML frontend receives from AppLoad instead.
for module in version search updates format followFeed modsStatus errorMessages timezones; do
	"$esbuild" "frontend/src/lib/$module.ts" --bundle --format=esm --target=es2017 \
		--alias:@=./frontend/src --alias:@bindings=./frontend/bindings \
		--legal-comments=none --log-level=warning --outfile="$out/$module.mjs"
	# The tablet's Qt (6.10) has no Array.flat or flatMap, and esbuild leaves library calls as they are; the shared TypeScript stays as
	# it is, and the module gets a local helper instead (not a change to Array.prototype: this runs in xochitl's own engine).
	if grep -q '\.flatMap(' "$out/$module.mjs"; then
		perl -0pi -e 's/\b([A-Za-z_\$][\w\$]*)\.flatMap\(/__flatMap($1, /g' "$out/$module.mjs"
		printf 'function __flatMap(list, f) { return Array.prototype.concat.apply([], Array.prototype.map.call(list, f)); }\n' | cat - "$out/$module.mjs" > "$out/$module.mjs.tmp" && mv "$out/$module.mjs.tmp" "$out/$module.mjs"
		if grep -q '\.flatMap(' "$out/$module.mjs"; then echo "gen-qml-lib: $module.mjs calls flatMap on something other than a name" >&2; exit 1; fi
	fi
done
echo "generated $(ls "$out"/*.mjs | wc -l | tr -d ' ') modules in $out"
