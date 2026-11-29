#!/usr/bin/env bash
# Runs the QML frontend's Qt Quick Tests headless in Docker (remarkable/tools/Dockerfile), then decodes the QR codes they drew with zbar.
#   scripts/remarkable/test-qml.sh [qmltestrunner args...]      e.g. -functions tst_backend::test_call
set -euo pipefail
cd "$(dirname "$0")/../.."

scripts/remarkable/gen-qml-lib.sh >/dev/null
image=remanager-qml-test
docker build -q -t "$image" remarkable/tools >/dev/null
docker run --rm --name "remanager-qml-test-$$" -v "$PWD/remarkable:/remarkable" -w /remarkable \
	-e QML_XHR_ALLOW_FILE_READ=1 -e QML_XHR_ALLOW_FILE_WRITE=1 "$image" sh -c '
		mkdir -p /tmp/qr
		qmltestrunner -input tests -import tests/mocks -import qml "$@"; status=$?
		if ls /tmp/qr/sample-*.pgm >/dev/null 2>&1; then python3 tools/check-qr.py || status=1; fi
		exit $status' sh "$@"
