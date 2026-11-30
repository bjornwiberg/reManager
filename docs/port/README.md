# reManager on the tablet (AppLoad port)

reManager running on the reMarkable itself, as an AppLoad app, so mods can be browsed, installed, removed and upgraded without a computer or phone. Work happens on the `port/appload` branch of a fork of `rmitchellscott/reManager`. Nothing has been proposed upstream.

## Screenshots

Rendered from the app's QML by Qt with recorded demo data (`scripts/remarkable/docs-screenshots.sh`), not photographed on a tablet. Paper Pro unless noted.

| Discover | All, with changes staged | Mod details |
|---|---|---|
| <img src="screenshots/discover.png" width="260" alt="Discover: Popular, New and Updated"> | <img src="screenshots/all.png" width="260" alt="All mods with an install and a removal staged"> | <img src="screenshots/details.png" width="260" alt="A mod's details and README"> |

| Changes to apply | Applying | A question during an install |
|---|---|---|
| <img src="screenshots/changes.png" width="260" alt="The staged changes"> | <img src="screenshots/applying.png" width="260" alt="Applying, with progress per mod"> | <img src="screenshots/prompt.png" width="260" alt="Hashtable rebuilt: how should the interface start?"> |

| System | A link as a QR code | Paper Pro Move |
|---|---|---|
| <img src="screenshots/system.png" width="260" alt="System: attention, device, maintenance"> | <img src="screenshots/qr.png" width="260" alt="A project link as a QR code"> | <img src="screenshots/move.png" width="260" alt="The Paper Pro Move's narrower screen"> |

| Landscape | Landscape, System |
|---|---|
| <img src="screenshots/landscape.png" width="400" alt="All mods in landscape"> | <img src="screenshots/landscape-system.png" width="400" alt="System in landscape, two columns"> |

## Status

| Milestone | State | Notes |
|---|---|---|
| [M0 Baseline](M0-baseline.md) | done | build, tests, flow command logs in [flows/](flows/README.md) |
| [M1 Local execution](M1-local-execution.md) | done | in-process SSH server (`internal/localssh`); `core` and the services unchanged |
| [M2 Headless backend](M2-backend.md) | done | AppLoad protocol (`internal/appload`), Wails bindings as the API, v1 allowlist |
| [M3 Surviving restarts](M3-surviving-restarts.md) | done | relay and daemon, leaves xochitl's cgroup; operation and plan results kept on disk |
| [M4 QML frontend](M4-frontend.md) | done | all ten mockup views; the backend applies plans and answers prompts nobody can |
| [M5 Packaging](M5-packaging.md), [INSTALL](INSTALL.md) | done, except the smoke test on a real tablet | AppLoad app, Vellum recipe, install paths 1 to 3 tested on the fake tablet |
| [M6 Other models](M6-other-models.md) | done in emulation | armv7 builds run under emulation; every screen size checked, upright and in landscape |

## Where things are

| Path | What |
|---|---|
| `main_remarkable.go`, `appload_*_remarkable.go` | the tablet's entry point, the bridge, plans |
| `connectionservice_dial_remarkable.go` | routes `dialTablet` to localssh |
| `services.go` | the service wiring shared by both entry points (moved from `main.go`) |
| `appload_watch_remarkable.go` | stalled operations, keep-awake only while something runs ([M5](M5-packaging.md#sleep-and-network-loss)) |
| `internal/localssh`, `internal/appload`, `internal/detach` | local SSH server, AppLoad framing, cgroup escape |
| `remarkable/` | QML frontend, its tests and tools, AppLoad manifest |
| `packaging/vellum/remanager-appload/VELBUILD` | the Vellum recipe |
| `scripts/remarkable/` | build, package, test, screenshots |

## Changes to shared code

Kept to the minimum, and none change behaviour on desktop, iOS or Android:

- `main.go` gets `//go:build !remarkable`.
- `services`, `newServices` and `version` move unchanged to `services.go`.
- `connectionservice_dial_linux.go` and `connectionservice_dial_other.go` get `&& !remarkable` in their build constraints.
- `scripts/fake-remarkable/systemctl` runs the fake xochitl in its own cgroup and kills that cgroup on stop, as systemd does. It falls back to the old behaviour without cgroup2.
- New test files only otherwise (`integration_portflows_test.go`, `integration_backend_test.go`, `integration_install_test.go`).

## Running everything

```sh
scripts/prepare-wails-fork.sh && (cd frontend && npm ci)       # once
go test ./... && go test -tags remarkable ./...                 # unit tests, desktop and tablet builds
go test -tags integration .                                     # Docker fake tablet; needs network for Vellum's index
scripts/remarkable/test-qml.sh                                  # QML frontend, headless Qt in Docker
scripts/remarkable/test-armv7.sh                                # armv7 builds under emulation
scripts/remarkable/package.sh && scripts/remarkable/build-apk.sh  # the app and its apk
scripts/remarkable/docs-screenshots.sh                          # the screenshots above
```

## Open

- **Smoke test on a real Paper Pro.** The checklist is in [M5](M5-packaging.md), including sleep during a download and rotation. After that, a reMarkable 2 and a Paper Pro Move.
- **Before submitting to Vellum:** fill in the recipe's maintainer, publish the tarballs as a release, and compute the checksums.
- **Before any PR upstream:** ask the maintainer about AI-written code (handover, risk 4).
- **Four integration tests fail on this machine** regardless of the port. Three are the live Vellum index having moved past the fake tablet's OS 3.27; one is Docker Desktop on macOS. See [M0](M0-baseline.md).
