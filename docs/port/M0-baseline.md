# M0 baseline: reManager on-device port

Recorded 2026-11-29 on macOS 26.6 (arm64), Docker Desktop 29.4.1, against upstream `7482839` (reManager 2.0.1).

## Steps

| Step | Command | Result |
|---|---|---|
| Patched Wails tree | `scripts/prepare-wails-fork.sh` | OK, Wails v3.0.0 plus 13 patches. Go fetched toolchain 1.26.11 (go.mod `toolchain`). |
| Frontend deps | `cd frontend && npm ci` | OK |
| Frontend build | `npm run build` | OK (chunk size warning only) |
| Frontend tests | `npm test` | 152 passed in 12 files |
| Go build and vet | `go build ./... && go vet ./...` | OK, no issues |
| Go unit tests | `go test ./...` | 310 passed in 28 packages |
| Integration tests | `go test -tags integration -count=1 .` | 167 passed, 3 skipped, 4 failed (below) |
| Flow logs | `REMANAGER_PORT_FLOWS=$PWD/docs/port/flows go test -tags integration -run TestPortFlow .` | 4 passed, see [flows/](flows/README.md) |

`go build ./...` fails until `frontend/dist` exists, because `main.go` embeds it. Build the frontend first.

## Deviations

### Skipped: need a real tablet
`TestConnectToRealDevice`, `TestTabletVellumResetAndReinstall`, `TestTabletOSInstallRebootAndBack`. These need `REMANAGER_TEST_HOST`, and the handover says not to run anything against a real tablet without asking.

### Failing: live Vellum index has moved past the fake tablet's OS
`TestModsLauncherChoice`, `TestSystemLauncherStartAndStop`, `TestSystemAdvancedLauncherCommands`.

These tests bootstrap the real Vellum and resolve against the live package index on a fake tablet pinned at OS `3.27.3.2` (`currentOSVersion` in `integration_harness_test.go`). The launcher packages in today's index need `remarkable-os>=3.28` (for example `standalone-rm-sync-0.1-r1[remarkable-os>=3.28]`), so `vellum add --simulate` cannot select packages. The cause is the environment and the date, not the code. Bumping `currentOSVersion` upstream would fix it. Not touched here, because it is shared test code.

### Failing: reconnect to a different tablet on Docker Desktop for macOS
`TestReconnectRefusesADifferentTablet` (`integration_connection_test.go:372`) fails every time (three reruns). The reconnect ends with `ERR_UNKNOWN` after about 1 s instead of `ERR_DEVICE_CHANGED`. The likely cause is how Docker Desktop handles `docker restart` with port forwarding on macOS. Upstream CI runs on Linux. The connection layer is out of v1 scope (replaced by local execution), so this has not been investigated further.

## Findings that change the plan

1. **`internal/executor.CommandExecutor` is not the main seam.** It is used only by `internal/vellum` and `internal/installer`. The services work on `*ssh.Client` directly through `core` (`core.go:79` `getClient`, `runCommand`, `runOperationCommand`, `NewSession`) and on SFTP (`core.go:99` `getSFTPClient`), in 13 files. The flow logs confirm SFTP (`internal-sftp`) is used in the v1 flows: catalog refresh, sleep screen, upgrade checks and OS checks.
2. **Cancellation is done on the tablet, not through the interface.** Streaming commands print `remanager-pid:$$` (`shared.go:262`), and a stop kills that process tree with a shell command (see `flows/04-cancel.log`). `CommandExecutor` has no context or cancel.
3. **The cassettes are at SSH level.** `internal/tablettest` replays them through an in-process SSH server (`server.go`, `replay.go`). Anything that keeps `*ssh.Client` as the transport can reuse them unchanged.
4. **Demo mode sends no commands.** It short-circuits in the services (`demo.go`), so it cannot produce flow logs. All flow logs come from the fake tablet.
5. The handover's `FAKE_VELLUM=off` exists. The harness sets it with `fakeTabletOptions{realVellum: true}`.
