# Installing veManager

veManager is an AppLoad app. It runs inside AppLoad, so it cannot install itself onto a tablet that has none: the first install always comes from outside. After that, the tablet manages its own mods.

It is packaged for Vellum as `vemanager`, and depends on `appload`, so Vellum also installs AppLoad, `qt-resource-rebuilder` and `xovi`, and checks they suit your OS. **It is not in the Vellum index yet**, so for now you build the package yourself and sideload it with Vellum. Vellum itself, and everything the package depends on, come from the index as usual.

First target: reMarkable Paper Pro. The same steps work for the reMarkable 1 and 2 with the armv7 package; those have only been tested in emulation.

<img src="screenshots/discover.png" width="240" alt="Discover"> <img src="screenshots/details.png" width="240" alt="Mod details"> <img src="screenshots/applying.png" width="240" alt="Applying changes">

*Rendered from the app's QML by Qt with recorded demo data (`scripts/remarkable/docs-screenshots.sh`), not photographed on a tablet. More in [the port's README](README.md#screenshots).*

## Install it today

### 1. Get the package

**Download it** from the [v1.1.1 release](https://github.com/bjornwiberg/veManager/releases/tag/appload-v1.1.1): `vemanager-1.1.1-r0-aarch64.apk` for a Paper Pro or Paper Pro Move, `vemanager-1.1.1-r0-armv7.apk` for a reMarkable 1 or 2.

**Or build it yourself.** You need Git, Go 1.26, Node.js with npm, and Docker (running). On a Mac or Linux:

```sh
git clone -b appload-v1.1.1 https://github.com/bjornwiberg/veManager.git
cd veManager
scripts/prepare-wails-fork.sh          # once: patches the Wails dependency
(cd frontend && npm ci)                # once: the frontend logic the tablet app shares
VERSION=1.1.1 scripts/remarkable/package.sh   # the app, built and checked
scripts/remarkable/build-apk.sh                # the package
```

The package is `build/remarkable/vemanager-1.1.1-r0-aarch64.apk`. For a reMarkable 1 or 2, build the armv7 one instead:

```sh
scripts/remarkable/package.sh build/remarkable arm
scripts/remarkable/build-apk.sh build/remarkable armv7    # vemanager-1.1.1-r0-armv7.apk
```

The package is unsigned, which is why the install below needs `--allow-untrusted`.

### 2. Get SSH access to the tablet

1. **Paper Pro and Paper Pro Move: turn on developer mode.** Settings › General › Paper Tablet › Software › Advanced › Developer mode ([reMarkable's documentation](https://developer.remarkable.com/documentation/developer-mode)). **It erases everything on the tablet**, so sync your documents to your reMarkable account first. The reMarkable 1 and 2 allow SSH without it.
2. Find the SSH password under Settings › Help › Copyright and licenses, in the GPLv3 Compliance section. Write it down: if the interface ever fails to start, SSH is the way in.
3. Connect the tablet to the computer with USB. (SSH over Wi-Fi is off by default on the Paper Pro; USB is simplest.)
4. Log in as root: `ssh root@10.11.99.1`. Check the OS version while there: `cat /etc/version` prints a build number; the version is also in Settings › General › Paper Tablet › Software.

### 3. Install Vellum, if the tablet has none

Either:

- **With reManager on a computer or phone:** connect to the tablet; reManager offers to install Vellum. Accept.
- **Over SSH:** follow the [vellum-cli README](https://github.com/vellum-dev/vellum-cli#readme): download `bootstrap.sh` to the tablet, check its SHA-256 against the value in the README of the current release (never this page), then run it.

Then, over SSH, check that AppLoad is available for your OS version:

```sh
vellum add --simulate appload
```

If that reports no candidate or an OS mismatch, AppLoad does not support your OS version yet, and neither can veManager.

### 4. Copy the package over and install it

From the computer:

```sh
scp build/remarkable/vemanager-1.1.1-r0-aarch64.apk root@10.11.99.1:/tmp/
```

On the tablet, over SSH:

```sh
vellum add --allow-untrusted /tmp/vemanager-1.1.1-r0-aarch64.apk
```

Vellum installs AppLoad, `qt-resource-rebuilder` and `xovi` from the index along with it. If it asks to rebuild the hashtable or how to start the interface, accept the defaults.

### 5. Start it

If the AppLoad launcher does not appear, restart the interface:

```sh
systemctl restart xochitl
```

On the tablet, open **AppLoad** from the sidebar in My files. If veManager is not listed, tap **Reload** (top right). Tap **veManager** to start it. To close it, tap Close, or swipe down about a centimetre from the middle of the top edge ([AppLoad's README](https://github.com/asivery/rm-appload)).

From then on the tablet manages its own mods, and you can close the SSH session. How to use it: [USER-GUIDE.md](USER-GUIDE.md).

### Updating and removing

- **Update:** download (or build) the new package, copy it over and run the same `vellum add --allow-untrusted …` (step 4). Until veManager is in the index, its Upgrades tab cannot offer updates to itself.
- **Remove:** `vellum del vemanager`. AppLoad and your other mods stay.
- **Coming from 1.0.0:** version 1.0.0 was called reManager on the tablet (package `remanager-appload`). Install veManager first, as above, then remove the old package with `vellum del remanager-appload` (in the other order, removing it can take AppLoad with it, which other apps may need). Your follows, stars and last result move over by themselves the first time veManager starts.

## Testing it on your own tablet

The app has been tested on a simulated tablet in Docker, not yet on a real one. For a first try:

- **Before:** sync your documents, write down the SSH password, and keep the computer and USB cable at hand. Turn off automatic OS updates (Settings, or veManager's System view) so an update does not turn the mods off mid-test.
- **What to try:** the smoke test in [M5](M5-packaging.md#smoke-test-on-the-paper-pro-manual-not-done): opening the app, installing and removing a small mod (jq), an upgrade, a mod that rebuilds the hashtable (the interface restarts), Close, keep installing, sleep during a download, and turning the tablet to landscape.
- **What to send back** when something is off: a photo of the screen, and over SSH:

  ```sh
  cat /run/vemanager/backend.log                 # the backend's log, until the next reboot
  cat /home/root/.config/veManager/appload-last-*.json 2>/dev/null   # the last operation and plan
  vellum list -I                                 # what is installed
  ```

  The backend's log is in `/run`, so it is gone after a reboot; copy it first.

### Backing out

- **The interface does not come back:** veManager undoes changes that make the interface crash by itself. Otherwise: `/home/root/xovi/exthome/appload/vemanager/backend/entry snapshot restore known-good` ([user guide](USER-GUIDE.md#snapshots-and-automatic-rollback)).
- **Remove the app:** `vellum del vemanager`. AppLoad and your other mods stay; `vellum del appload` removes AppLoad too.
- **The interface does not come back** after an install or restart: log in over SSH and run `systemctl restart xochitl`. If it still fails, remove what you installed last with `vellum del <name>` and restart it again.
- **No way in at all** (no interface, no SSH): reMarkable's recovery for the Paper Pro restores the tablet, as with any modification. This has not happened in testing, but it is why the SSH password matters.

## Once it is in the Vellum index

### With reManager on a computer or phone (recommended)

1. Connect to the tablet once, over USB or Wi-Fi, with reManager on a computer or phone (developer mode and the SSH password, as reManager explains).
2. If Vellum is not installed, reManager offers to install it. Accept.
3. In Mods › Discover, find **vemanager** and add it, then Apply.
4. Restart the interface if the AppLoad launcher does not appear. Open AppLoad and start **veManager**.

### SSH only

Steps 2 and 3 above, then `vellum add vemanager`, then step 5.

## After an OS update

An OS update turns xovi off, and every mod with it, veManager included. Your files and mods stay; they just do not load. To turn them back on, use either:

- over SSH:

  ```sh
  vellum reenable
  ```

- or **Reenable** in reManager on a computer or phone.

veManager cannot tell you this after an update, since it does not run then. While automatic OS updates are on, its System view warns about it and offers to turn them off (System › Turn off automatic updates), so you choose when an update happens and can have SSH or a computer at hand.

## How the published package is built

`packaging/vellum/vemanager/VELBUILD` is the recipe for the Vellum repository's `vbuild`. It builds from source: the GitHub archive of the tag `appload-v<version>`, in Vellum's Go toolchain image with Qt's `rcc`, through `scripts/remarkable/build-app.sh` (Go and `rcc` only; the generated QML modules and the icon are committed). `scripts/remarkable/vbuild-local.sh [aarch64|armv7]` runs the recipe's `build()` and `package()` locally in that image and checks the result loads as AppLoad loads it. `package.sh` builds the same app for development and checks it the same way, and `build-apk.sh` packs it with the recipe's `package()` for sideloading and the tests. For a new version: tag `appload-v<version>`, then put the archive's checksum in the recipe.

## Tested

`go test -tags integration -run 'TestPortInstall' .` installs the package with the real Vellum on the fake tablet, which starts without Vellum (`FAKE_VELLUM=off`), on a 3.29 OS so that AppLoad's OS constraint holds:

- **through reManager:** reManager's `BootstrapVellum` over SSH, then the sideload;
- **SSH only:** `bootstrap.sh --offline`, with checksums verified, then the sideload;
- **after an OS update:** a simulated OS update (`vellum reenable status` says `needed`), then `vellum reenable`.

After each, the app directory is checked, and its installed backend is started the way AppLoad starts it and answers. It sees itself and AppLoad installed. Not tested: these steps on a real tablet (the smoke test in [M5](M5-packaging.md)).
