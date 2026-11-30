# Installing reManager on the tablet

reManager on the tablet is an AppLoad app. It runs inside AppLoad, so it cannot install itself onto a tablet that has none: the first install always comes from outside. After that, the tablet manages its own mods.

It is packaged for Vellum as `remanager-appload`, and depends on `appload`, so Vellum also installs AppLoad, `qt-resource-rebuilder` and `xovi`, and checks they suit your OS. **It is not in the Vellum index yet**, so for now you build the package yourself and sideload it with Vellum. Vellum itself, and everything the package depends on, come from the index as usual.

First target: reMarkable Paper Pro. The same steps work for the reMarkable 1 and 2 with the armv7 package; those have only been tested in emulation.

## Install it today

### 1. Build the package (on a computer)

You need Git, Go 1.26, Node.js with npm, and Docker (running). On a Mac or Linux:

```sh
git clone -b port/appload https://github.com/bjornwiberg/reManager.git
cd reManager
scripts/prepare-wails-fork.sh          # once: patches the Wails dependency
(cd frontend && npm ci)                # once: the frontend logic the tablet app shares
scripts/remarkable/package.sh          # the app, built and checked
scripts/remarkable/build-apk.sh        # the package
```

The package is `build/remarkable/remanager-appload-0.1.0-r0-aarch64.apk`. For a reMarkable 1 or 2, build the armv7 one instead:

```sh
scripts/remarkable/package.sh build/remarkable arm
scripts/remarkable/build-apk.sh build/remarkable armv7    # remanager-appload-0.1.0-r0-armv7.apk
```

The package is unsigned, which is why the install below needs `--allow-untrusted`.

### 2. Get SSH access to the tablet

1. On the Paper Pro and Paper Pro Move, turn on developer mode, as reMarkable's support pages describe. **It factory-resets the tablet, so back up first.** The reMarkable 1 and 2 allow SSH without it.
2. Connect the tablet with USB, or put it on the same Wi-Fi as the computer.
3. Find the SSH password the tablet shows (on recent OS versions under Settings › Help › Copyrights and licenses).
4. Check you can log in as root: `ssh root@10.11.99.1` over USB, or the tablet's Wi-Fi address.

### 3. Install Vellum, if the tablet has none

Either:

- **With reManager on a computer or phone:** connect to the tablet; reManager offers to install Vellum. Accept.
- **Over SSH:** follow the [vellum-cli README](https://github.com/vellum-dev/vellum-cli#readme): download `bootstrap.sh` to the tablet, check its SHA-256 against the value in the README of the current release (never this page), then run it.

Then, over SSH, check that AppLoad is available for your OS version:

```sh
vellum add --simulate appload
```

If that reports no candidate or an OS mismatch, AppLoad does not support your OS version yet, and neither can reManager on the tablet.

### 4. Copy the package over and install it

From the computer:

```sh
scp build/remarkable/remanager-appload-0.1.0-r0-aarch64.apk root@10.11.99.1:/tmp/
```

On the tablet, over SSH:

```sh
vellum add --allow-untrusted /tmp/remanager-appload-0.1.0-r0-aarch64.apk
```

Vellum installs AppLoad, `qt-resource-rebuilder` and `xovi` from the index along with it. If it asks to rebuild the hashtable or how to start the interface, accept the defaults.

### 5. Start it

If the AppLoad launcher does not appear, restart the interface:

```sh
systemctl restart xochitl
```

Open AppLoad on the tablet (see [AppLoad's README](https://github.com/asivery/rm-appload) for where it appears) and start **reManager**. From then on the tablet manages its own mods, and you can close the SSH session.

### Updating and removing

- **Update:** after `git pull`, build again (step 1), then copy the new package over and run the same `vellum add --allow-untrusted …` (step 4). Until reManager is in the index, its Upgrades tab cannot offer updates to itself.
- **Remove:** `vellum del remanager-appload`. AppLoad and your other mods stay.

## Once it is in the Vellum index

### With reManager on a computer or phone (recommended)

1. Connect to the tablet once, over USB or Wi-Fi, with reManager on a computer or phone (developer mode and the SSH password, as reManager explains).
2. If Vellum is not installed, reManager offers to install it. Accept.
3. In Mods › Discover, find **remanager-appload** and add it, then Apply.
4. Restart the interface if the AppLoad launcher does not appear. Open AppLoad and start **reManager**.

### SSH only

Steps 2 and 3 above, then `vellum add remanager-appload`, then step 5.

## After an OS update

An OS update turns xovi off, and every mod with it, reManager on the tablet included. Your files and mods stay; they just do not load. To turn them back on, use either:

- over SSH:

  ```sh
  vellum reenable
  ```

- or **Reenable** in reManager on a computer or phone.

reManager on the tablet cannot tell you this after an update, since it does not run then. While automatic OS updates are on, its System view warns about it and offers to turn them off (System › Turn off automatic updates), so you choose when an update happens and can have SSH or a computer at hand.

## How the published package is built

`packaging/vellum/remanager-appload/VELBUILD` is the recipe for the Vellum repository's `vbuild`, with release tarballs as its source (`appload-v<version>` on the fork). `package.sh` builds the static backend, compiles the QML into `resources.rcc` with Qt's `rcc`, and checks that the result loads the way AppLoad loads it; `build-apk.sh` does in essence what `vbuild` does with the recipe, for sideloading and the tests. Before submitting to Vellum: fill in the recipe's maintainer, publish the tarballs as a release, and compute the checksums ([M5](M5-packaging.md)).

## Tested

`go test -tags integration -run 'TestPortInstall' .` installs the package with the real Vellum on the fake tablet, which starts without Vellum (`FAKE_VELLUM=off`), on a 3.29 OS so that AppLoad's OS constraint holds:

- **through reManager:** reManager's `BootstrapVellum` over SSH, then the sideload;
- **SSH only:** `bootstrap.sh --offline`, with checksums verified, then the sideload;
- **after an OS update:** a simulated OS update (`vellum reenable status` says `needed`), then `vellum reenable`.

After each, the app directory is checked, and its installed backend is started the way AppLoad starts it and answers. It sees itself and AppLoad installed. Not tested: these steps on a real tablet (the smoke test in [M5](M5-packaging.md)).
