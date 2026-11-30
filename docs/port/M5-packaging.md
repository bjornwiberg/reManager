# M5: packaging, and what is left for the real tablet

## The AppLoad app

`scripts/remarkable/package.sh` builds `build/remarkable/remanager/`, which goes to `/home/root/xovi/exthome/appload/remanager/` on the tablet:

| File | From |
|---|---|
| `manifest.json` | `remarkable/app/manifest.json`: id `remanager`, entry `/qml/Main.qml`, `loadsBackend: true`, one frontend at a time, aspect ratio `auto` |
| `icon.png` | `build/appicon.png`, 256 px, greyscale |
| `resources.rcc` | `remarkable/qml` (QML, `js/`, and `lib/` generated from the desktop frontend), compiled with Qt's `rcc` |
| `backend/entry` | `scripts/remarkable/build-backend.sh`: static arm64, `-tags server,remarkable,production` |

It also writes `remanager-appload-aarch64.tar.gz` of that directory, the source the Vellum recipe installs.

Before finishing, `package.sh` loads `resources.rcc` the way AppLoad does (`remarkable/tools/rccload`, after AppLoad's `src/library.cpp`): registered under a random prefix, then `qrc:/<prefix>/qml/Main.qml`. It checks the root has `close()` and `unloading()`. That catches the risky part, relative imports of ES modules from inside a binary resource.

## The Vellum package

`packaging/vellum/remanager-appload/VELBUILD`:

- `pkgname=remanager-appload`, `arch="aarch64"` (armv7 in M6), `depends="appload"`.
- AppLoad pulls in `qt-resource-rebuilder` and `xovi`, and carries the OS constraint (`remarkable-os`).
- `package()` copies the app directory into place.
- `postdeinstall` cleans up only on purge. The backend is not stopped on upgrade or removal, because reManager may be the one upgrading or removing itself. A daemon left running exits after 15 minutes without a frontend.

To submit it to the Vellum repository:

1. Fill in the maintainer.
2. Publish the tarball as a release (the `source` URL expects `appload-v<version>` on the fork).
3. Run their `scripts/update-checksums.sh`.

`scripts/remarkable/build-apk.sh` builds an unsigned `.apk` locally for sideloading and the tests. It sources the recipe, runs its `package()`, and packs the result with apk-tools 3 (`apk mkpkg`), which is the apk Vellum uses. Alpine's `abuild` refuses packages that install under `/home`, which every Vellum package does.

## First install and recovery (M5b)

See [INSTALL.md](INSTALL.md). `TestPortInstallOverSSH` and `TestPortInstallThroughDesktopReManager` cover paths 1, 2 and 3 against the fake tablet (`FAKE_VELLUM=off`, a 3.29 OS). Both pass.

## Smoke test on the Paper Pro (manual, not done)

Not run: the handover says to ask before anything runs against a real tablet, and none was available. To do it:

1. `scripts/remarkable/package.sh && scripts/remarkable/build-apk.sh`, copy `build/remarkable/remanager-appload-*.apk` to the tablet, then `vellum add --allow-untrusted /tmp/remanager-appload-*.apk`.
2. Restart the interface. Open AppLoad, then reManager. Check:
   - the header says Paper Pro;
   - Discover lists mods;
   - Installed matches `vellum list -I`.
3. **Install** a small mod with no hooks (jq or less): stage it, Apply, Done. Check `vellum list -I`.
4. **Uninstall** it: Installed, the trash icon, Apply.
5. **Upgrade:** install an older release over SSH (`vellum add <mod>=<older>`), then Upgrades, Upgrade, Apply.
6. **With a xochitl restart:** install a hashtable mod (one that depends only on `qt-resource-rebuilder`). Answer Build hashtable, then Start with mods. The interface restarts; reopen reManager. The banner should say Last changes applied.
7. **Close, keep installing:** start the same kind of install, tap Close, then Close, keep installing. Wait for the restart, reopen, and check the result banner.
8. In `/run/remanager/backend.log` check:
   - `left N cgroup hierarchies`;
   - no `could not leave xochitl's cgroup`;
   - `plan … succeeded`.
9. **Swipe** from the top center to the middle with nothing running. `pgrep -f 'entry --daemon'` should be empty within a few seconds.
10. **Sleep during a download:** stage a large mod (micro), Apply, and press the power button while it says Downloading. Wake it after about a minute. The plan should either finish or fail within about a minute with a reason, never stay on Applying; Retry should then work. Repeat with a sleep of ten minutes or more, and with Wi-Fi turned off instead of sleeping.
11. **Keep-awake:** with the screen-sleep timeout at its shortest, start an install and leave the tablet: it should not sleep until the install ends, and should sleep as usual once it has.
12. **Rotation:** turn the tablet to landscape with reManager open, and back. Check whether AppLoad turns its window, and that the layout follows ([M6](M6-other-models.md)).

Things to watch, which the fake tablet cannot show:

- **Qt version.** The QML is tested on Qt 6.11; the Paper Pro has an older Qt.
- **Keyboard for search.** Whether a keyboard appears in the search field.
- **Fonts.** The tablet's default font is used.
- **E-ink refresh.** Ghosting after page changes.
- **Memory.** The backend binary is 17 MB.
- **A real suspend.** The fake tablet's sleep is `docker pause`, which freezes processes but lets the clocks run, and its network loss is a proxy (see [sleep and network loss](#sleep-and-network-loss)).

## Sleep and network loss

When the tablet sleeps, every process freezes and Wi-Fi goes off; on waking, a download may carry on, fail, or wait for data that never comes. On the tablet reManager downloads packages itself (proxy mode, on by default) and hands them to Vellum.

- **Downloads** already give up after 60 s without data (`httputil.GetStreaming`), and a refused or dropped connection fails at once. The install then fails, and Retry applies again. Such errors read like "failed to download jq: context canceled", so the backend adds that the network went away during a download, for example in sleep (`explainNetworkError`).
- **Anything else that hangs** (Vellum, apk, a hook) is caught by the backend's watchdog (`appload_watch_remarkable.go`): an operation that reports nothing for 10 minutes, and is not waiting for an answer, is cancelled (`op:stalled`); a plan then fails with a message that names sleep as the likely cause. The hashtable rebuild, the longest silent step, takes about a minute.
- Both use Go's monotonic clock, which does not advance while the tablet is suspended, so time asleep never counts towards either limit.
- **Keep-awake.** reManager's connect keeps the tablet awake while connected (Settings › Prevent sleep, on by default), which on the tablet would have been as long as the backend lives, including the idle minutes after the app closes. The backend now turns it on only while an operation or plan runs. The power button still sleeps the tablet, so the Applying screen says not to.
- **The catalog after a sleep.** Nothing tells the app the tablet woke, but its minute timer sees the wall clock jump; if the catalog is then older than an hour, it is refreshed quietly 30 s later, once Wi-Fi is back. The refresh button next to search does it any time.

Tested:

- `TestPortSleepAndNetworkLoss` (integration): a real package download from packages.vellum.delivery through a proxy in the test, on the fake tablet: a short `docker pause` that the connection survives (the install succeeds); a pause that loses the connection (the plan fails within 90 s of waking, with a reason, and applying again succeeds; with the test's 45 s limit the watchdog gets there before the 60 s download guard, while on the tablet, with 10 minutes, the guard does); a dropped connection without a pause (fails at once, applying again succeeds); 20 s without network that then comes back (succeeds); and an install whose Vellum step hangs silently (stopped as stalled after the limit, its process gone; keep-awake pulses while it runs and stops after).
- Unit tests: `appload_watch_remarkable_test.go` (what counts as stalled, the plan failing, keep-awake on and off, the explanation for download errors), and `tst_app.qml` (the refresh after a sleep, quiet failures, the stalled message).

