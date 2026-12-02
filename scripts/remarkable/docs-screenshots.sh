#!/usr/bin/env bash
# Renders the tablet app's screens (scripts/remarkable/screenshots.sh) and writes the ones the docs show to docs/port/screenshots, at half
# size and in greyscale, as e-ink shows them. They are rendered by Qt from the app's QML with recorded demo data, not taken on a tablet.
#   scripts/remarkable/docs-screenshots.sh
set -euo pipefail
cd "$(dirname "$0")/../.."
raw=$(mktemp -d)
trap 'rm -rf "$raw"' EXIT
scripts/remarkable/screenshots.sh "$raw" >/dev/null
out=docs/port/screenshots
mkdir -p "$out"
# published name : rendered file
pairs="discover:1-discover all:3-all-with-changes details:7-details changes:8-changes applying:9-applying prompt:10-prompt
system:6-system safety:6b-safety rollback-saving:rollback-1-saving rollback-checking:rollback-2-checking rollback-blocked:rollback-3-apply-blocked rollback-undoing:rollback-4-undoing rollback-undone-details:rollback-5-undone-details rollback-undone:rollback-6-undone rollback-healthy:rollback-7-healthy qr:11-qr move:move-1-all landscape:landscape-rmpp-1-all landscape-system:landscape-rmpp-2-system
installed:4-installed upgrades:5-upgrades follow:follow-overview incompatible:incompatible own-details:local-details"
docker run --rm -v "$raw:/raw:ro" -v "$PWD/$out:/out" vemanager-qml-test sh -ec '
	for pair in '"$(echo $pairs)"'; do
		name=${pair%%:*} file=${pair#*:}
		magick "/raw/$file.png" -resize 50% -colorspace Gray -depth 8 -define png:compression-level=9 "/out/$name.png" 2>/dev/null ||
			convert "/raw/$file.png" -resize 50% -colorspace Gray -depth 8 -define png:compression-level=9 "/out/$name.png"
	done'
ls -la "$out"
