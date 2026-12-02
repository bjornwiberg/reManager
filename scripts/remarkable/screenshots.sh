#!/usr/bin/env bash
# Renders the QML frontend's main screens to PNG (remarkable/tools/screens) at the Paper Pro's 1620 x 2160 (the mockups at twice their size), the Move, and landscape, into the given directory.
#   scripts/remarkable/screenshots.sh <out dir>
set -euo pipefail
cd "$(dirname "$0")/../.."
out=$(cd "${1:?usage: screenshots.sh <out dir>}" && pwd)
scripts/remarkable/gen-qml-lib.sh >/dev/null
docker build -q -t vemanager-qml-test remarkable/tools >/dev/null
docker run --rm --name "vemanager-qml-screens-$$" -v "$PWD/remarkable:/remarkable" -v "$out:/out" -w /remarkable \
	-e QML_XHR_ALLOW_FILE_READ=1 vemanager-qml-test qmltestrunner -input tools/screens -import tests/mocks -import qml
