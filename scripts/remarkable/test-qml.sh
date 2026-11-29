#!/usr/bin/env bash
# Runs the QML frontend's Qt Quick Tests headless in Docker (remarkable/tools/Dockerfile).
#   scripts/remarkable/test-qml.sh [qmltestrunner args...]      e.g. -functions tst_backend::test_call
set -euo pipefail
cd "$(dirname "$0")/../.."

scripts/remarkable/gen-qml-lib.sh >/dev/null
image=remanager-qml-test
docker build -q -t "$image" remarkable/tools >/dev/null
docker run --rm --name "remanager-qml-test-$$" -v "$PWD/remarkable:/remarkable" -w /remarkable "$image" \
	qmltestrunner -input tests -import tests/mocks -import qml "$@"
