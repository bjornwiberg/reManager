# veManager on the tablet (AppLoad port)

veManager: a manager for Vellum mods running on the reMarkable itself, as an AppLoad app, so mods can be browsed, installed, removed and upgraded without a computer or phone. It began as a port of reManager to the tablet and was called that up to 1.0.0; from 1.1.0 it is veManager (package `vemanager`), with its own icon and User-Agent, and it no longer fetches reManager's hosted metadata (remanager.io). The milestone notes below (M0–M6) are kept as written, with the old name and paths. Version 1.2.1, tested on a reMarkable Paper Pro (OS 3.28, Qt 6.10.3). Work happens on the `port/appload` branch of `bjornwiberg/veManager`, a fork of `rmitchellscott/reManager`. Nothing has been proposed upstream.

## For users

| Document | What |
|---|---|
| [USER-GUIDE.md](USER-GUIDE.md) | how to use it: every screen, changes, following, System, e-ink, sleep, troubleshooting |
| [INSTALL.md](INSTALL.md) | installing it (from the release, or built yourself), updating, removing, after an OS update |
| [remarkable/README.md](../../remarkable/README.md) | the package's page in the Vellum catalog |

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

| Installed | Upgrades | Incompatible mods, last |
|---|---|---|
| <img src="screenshots/installed.png" width="260" alt="Installed, with a removal staged"> | <img src="screenshots/upgrades.png" width="260" alt="Upgrades"> | <img src="screenshots/incompatible.png" width="260" alt="Incompatible mods, dimmed with their reason"> |

| From developers you follow | A sideloaded mod's details | |
|---|---|---|
| <img src="screenshots/follow.png" width="260" alt="New mods from a followed developer"> | <img src="screenshots/own-details.png" width="260" alt="Details from what Vellum has installed"> | |

| Landscape | Landscape, System |
|---|---|
| <img src="screenshots/landscape.png" width="400" alt="All mods in landscape, three columns"> | <img src="screenshots/landscape-system.png" width="400" alt="System in landscape, two columns"> |

## Status

| Milestone | State | Notes |
|---|---|---|
| [M0 Baseline](M0-baseline.md) | done | build, tests, flow command logs in [flows/](flows/README.md) |
| [M1 Local execution](M1-local-execution.md) | done; replaced in 1.2.2 | commands run as local processes and files are read directly (`internal/remote`); 1.0 to 1.2.1 used an in-process SSH server |
| [M2 Headless backend](M2-backend.md) | done | AppLoad protocol (`internal/appload`), Wails bindings as the API, v1 allowlist |
| [M3 Surviving restarts](M3-surviving-restarts.md) | done | relay and daemon, leaves xochitl's cgroup; operation and plan results kept on disk |
| [M4 QML frontend](M4-frontend.md) | done | all ten mockup views; the backend applies plans and answers prompts nobody can |
| [M5 Packaging](M5-packaging.md), [INSTALL](INSTALL.md) | done; tested on a real Paper Pro | AppLoad app, Vellum recipe, install paths 1 to 3 tested on the fake tablet; sideloaded and used on a Paper Pro (OS 3.28) |
| [M6 Other models](M6-other-models.md) | done in emulation | armv7 builds run under emulation; every screen size checked, upright and in landscape |

## Where things are

| Path | What |
|---|---|
| `main_remarkable.go`, `appload_*_remarkable.go` | the tablet's entry point, the bridge, plans |
| `connectionservice_dial_remarkable.go` | connects the services to this tablet directly (`remote.Local`), with no SSH |
| `services.go` | the service wiring shared by both entry points (moved from `main.go`) |
| `appload_watch_remarkable.go` | stalled operations, keep-awake only while something runs ([M5](M5-packaging.md#sleep-and-network-loss)) |
| `appload_localinfo_remarkable.go` | `Backend.LocalPackageInfo`: an installed mod the catalog lacks, from `vellum info` |
| `internal/remote`, `internal/appload`, `internal/detach` | how the services reach the tablet (SSH, or local on the tablet), AppLoad framing, cgroup escape |
| `remarkable/` | QML frontend, its tests and tools, AppLoad manifest |
| `packaging/vellum/vemanager/VELBUILD` | the Vellum recipe |
| `scripts/remarkable/` | build, package, test, screenshots |

## Changes to shared code

Kept to the minimum, and none change behaviour on desktop, iOS or Android:

- `main.go` gets `//go:build !remarkable`.
- `services`, `newServices` and `version` move unchanged to `services.go`.
- `connectionservice_dial_linux.go` and `connectionservice_dial_other.go` get `&& !remarkable` in their build constraints.
- `scripts/fake-remarkable/systemctl` runs the fake xochitl in its own cgroup and kills that cgroup on stop, as systemd does. It falls back to the old behaviour without cgroup2.
- `internal/vellum/metadata.go`: the `RemanagerMetadataURL` constant moves to `metadata_hosted.go` (`!remarkable`, unchanged value); `metadata_hosted_remarkable.go` leaves it empty, so the tablet keeps the embedded fallback and never contacts remanager.io.
- `internal/httputil/useragent_remarkable.go` (new, `remarkable` only): `InitProduct`, so the tablet's User-Agent is `veManager/<version>`.
- reManager's desktop and mobile packaging, store assets, guide and CI are deleted (`scripts/remarkable/removed-from-remanager.txt`). `scripts/remarkable/merge-remanager.sh` merges reManager's main and keeps them deleted.
- New test files only otherwise (`integration_portflows_test.go`, `integration_backend_test.go`, `integration_install_test.go`).

## Running everything

```sh
scripts/prepare-wails-fork.sh && (cd frontend && npm ci)       # once
go test ./... && go test -tags remarkable ./...                 # unit tests, desktop and tablet builds
go test -tags integration .                                     # Docker fake tablet; needs network for Vellum's index
scripts/remarkable/test-qml.sh                                  # QML frontend, headless Qt in Docker
scripts/remarkable/test-armv7.sh                                # armv7 builds under emulation
VERSION=1.2.1 scripts/remarkable/package.sh && scripts/remarkable/build-apk.sh  # the app and its apk
scripts/remarkable/docs-screenshots.sh                          # the screenshots above
```

## Open

- **Still to try on a real tablet:** sleep during a download, keep-awake with the shortest sleep timeout, and AppLoad's rotation ([M5](M5-packaging.md) checklist); then a reMarkable 2 and a Paper Pro Move.
- **Publishing:** 1.0.0 was submitted to Vellum as `remanager-appload`; review asked for a new name, icon and User-Agent (done in 1.1.0, now `vemanager`) and raised the lack of a known-good snapshot, planned as snapshot / rollback / restore for 1.2.0.
- **Before any PR upstream:** ask the maintainer about AI-written code (handover, risk 4).
- **Four integration tests fail on this machine** regardless of the port. Three are the live Vellum index having moved past the fake tablet's OS 3.27; one is Docker Desktop on macOS. See [M0](M0-baseline.md).
