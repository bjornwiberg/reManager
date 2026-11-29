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
done
echo "generated $(ls "$out"/*.mjs | wc -l | tr -d ' ') modules in $out"
