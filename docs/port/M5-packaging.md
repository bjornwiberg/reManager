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

Things to watch, which the fake tablet cannot show:

- **Qt version.** The QML is tested on Qt 6.11; the Paper Pro has an older Qt.
- **Keyboard for search.** Whether a keyboard appears in the search field.
- **Fonts.** The tablet's default font is used.
- **E-ink refresh.** Ghosting after page changes.
- **Memory.** The backend binary is 17 MB.
