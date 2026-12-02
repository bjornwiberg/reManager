#!/usr/bin/env bash
# Runs the QML frontend's Qt Quick Tests headless in Docker (remarkable/tools/Dockerfile), then decodes the QR codes they drew with zbar.
#   scripts/remarkable/test-qml.sh [qmltestrunner args...]      e.g. -functions tst_backend::test_call
set -euo pipefail
cd "$(dirname "$0")/../.."

scripts/remarkable/gen-qml-lib.sh >/dev/null
# The generated modules and the icon are committed, so the Vellum recipe builds with only Go and rcc (build-app.sh): they must match
# their sources.
if ! git diff --quiet -- remarkable/qml/lib || [ -n "$(git ls-files --others --exclude-standard remarkable/qml/lib)" ]; then
	echo "test-qml: remarkable/qml/lib differs from frontend/src/lib; commit the regenerated modules" >&2
	exit 1
fi
docker build -q -t vemanager-qml-test remarkable/tools >/dev/null
if ! docker run --rm -v "$PWD/remarkable/app:/a:ro" vemanager-qml-test sh -c 'grep -v "^#" /a/icon.mvg > /tmp/i.mvg && magick -size 256x256 xc:white -draw @/tmp/i.mvg -colorspace Gray -depth 8 /tmp/icon.png && magick compare -metric AE /a/icon.png /tmp/icon.png null: 2>&1 | grep -q "^0 "'; then
	echo "test-qml: remarkable/app/icon.png differs from icon.mvg; render it again (see icon.mvg)" >&2
	exit 1
fi

# Constructs the tablet's Qt does not have, though the Qt here does. Its Qt is built without accessibility: an Accessible attached property
# stops the file from loading ("Non-existent attached object", seen on a Paper Pro with OS 3.28, Qt 6.10.3).
if grep -rnE '\bAccessible\.' remarkable/qml --include='*.qml' | grep -v '^remarkable/qml/lib/'; then
	echo "test-qml: the tablet's Qt has no Accessible attached properties (built without accessibility); remove them" >&2
	exit 1
fi
# Library functions the tablet's JavaScript engine (Qt 6.10) does not have; the Qt here runs them, so only a look at the code finds them.
# gen-qml-lib.sh replaces flatMap in the generated modules.
if grep -rnE '\.(flat|flatMap|at|findLast|findLastIndex|toSorted|toReversed|replaceAll|matchAll|trimStart|trimEnd)\(|Object\.(fromEntries|hasOwn)\(|Promise\.allSettled|structuredClone' \
		remarkable/qml --include='*.qml' --include='*.mjs'; then
	echo "test-qml: the tablet's Qt 6.10 lacks the functions above" >&2
	exit 1
fi
# The files tst_load compiles.
(cd remarkable && find qml -name '*.qml' -not -path 'qml/lib/*' | sort | python3 -c 'import json,sys; print(json.dumps(sys.stdin.read().split()))') > remarkable/tests/qml-files.json
image=vemanager-qml-test
docker build -q -t "$image" remarkable/tools >/dev/null
docker run --rm --name "vemanager-qml-test-$$" -v "$PWD/remarkable:/remarkable" -w /remarkable \
	-e QML_XHR_ALLOW_FILE_READ=1 -e QML_XHR_ALLOW_FILE_WRITE=1 "$image" sh -c '
		mkdir -p /tmp/qr
		qmltestrunner -input tests -import tests/mocks -import qml "$@" 2>&1 | tee /tmp/run.log; status=$?
		status=$(sed -n "s/^Totals: .* \([0-9]*\) failed.*/\1/p" /tmp/run.log | head -n 1); [ "${status:-1}" = 0 ] || status=1
		# A warning that points into a QML file is a failure too: on the tablet it is often the first sign of a file that does not load.
		if grep -E "\.qml:[0-9]+(:[0-9]+)?: " /tmp/run.log | grep -v "^PASS\|^FAIL"; then echo "test-qml: QML warnings above" >&2; status=1; fi
		if ls /tmp/qr/sample-*.pgm >/dev/null 2>&1; then python3 tools/check-qr.py || status=1; fi
		exit $status' sh "$@"
