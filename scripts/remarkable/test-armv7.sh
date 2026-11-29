#!/usr/bin/env bash
# Runs the on-device code built for armv7 (reMarkable 1 and 2) under emulation: the native packages' tests (localssh, appload, detach)
# and the backend answering through appload-mock, as AppLoad starts it. Uses arm32v7/alpine, an armv7-only image, so a host's own
# alpine:3 stays its native architecture.
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
for p in localssh appload detach; do
	GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go test -c -o "$work/$p.test" "./internal/$p/"
done
scripts/remarkable/build-backend.sh "$work/entry" arm >/dev/null
GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -o "$work/appload-mock" ./internal/appload/cmd/appload-mock
docker run --rm --platform linux/arm/v7 --name "remanager-armv7-$$" -v "$work:/t:ro" -e HOME=/root -e REMANAGER_RUNTIME_DIR=/tmp/rm arm32v7/alpine:3 sh -ec '
	echo "arch: $(uname -m)"
	apk add -q procps >/dev/null 2>&1
	cd /tmp
	for p in localssh appload detach; do printf "%s: " $p; /t/$p.test -test.timeout 300s 2>&1 | tail -1; done
	out=$( (echo "{\"type\":-2,\"contents\":\"1\"}"; sleep 3; echo "{\"type\":1,\"contents\":\"{\\\"id\\\":1,\\\"method\\\":\\\"Backend.Status\\\",\\\"args\\\":[]}\"}"; sleep 2) | /t/appload-mock /t/entry 2>/dev/null)
	echo "$out" | grep -q "backend:hello" && echo "$out" | grep -q "\\\\\"id\\\\\":1,\\\\\"result\\\\\"" && echo "backend: PASS" || { echo "backend: FAIL"; echo "$out"; exit 1; }'
