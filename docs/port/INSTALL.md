# Installing reManager on the tablet

reManager on the tablet is an AppLoad app. It runs inside AppLoad, so it cannot install itself onto a tablet that has none: the first install always comes from outside. After that, the tablet manages its own mods, reManager included.

It is packaged for Vellum as `remanager-appload`. It depends on `appload`, so Vellum also installs AppLoad, `qt-resource-rebuilder` and `xovi`, and checks they suit your OS.

First target: reMarkable Paper Pro.

## Path 1: with reManager on a computer or phone (recommended)

1. Connect to the tablet once, over USB or Wi-Fi, with reManager on a computer or phone (developer mode and the SSH password, as reManager explains).
2. If Vellum is not installed, reManager offers to install it. Accept.
3. In Mods › Discover, find **remanager-appload** and add it, then Apply. *Until the package is in the Vellum index, sideload it instead: see the last step of path 2.*
4. Restart the interface if the AppLoad launcher does not appear. Open AppLoad and start **reManager**.

From then on the tablet manages itself.

## Path 2: SSH only

1. Enable developer mode on the tablet and connect over SSH as `root`, with the password the tablet shows once developer mode is on.
2. Install Vellum with its bootstrap script, from the [vellum-cli README](https://github.com/vellum-dev/vellum-cli#readme): download `bootstrap.sh`, check its SHA-256 against the value in the README of the current release, then run it. Always take the checksum from the README of the current release, never from this page.
3. Install the app:

   ```sh
   vellum add remanager-appload
   ```

   Until it is in the index, copy the package to the tablet (for example with `scp` to `/tmp`) and sideload it:

   ```sh
   vellum add --allow-untrusted /tmp/remanager-appload-*.apk
   ```

4. Restart the interface (`systemctl restart xochitl`) if the AppLoad launcher does not appear.

## Path 3: after an OS update

An OS update turns xovi off, and every mod with it, reManager on the tablet included. Your files and mods stay; they just do not load. To turn them back on, use either:

- over SSH:

  ```sh
  vellum reenable
  ```

- or **Reenable** in reManager on a computer or phone.

reManager on the tablet cannot tell you this after an update, since it does not run then. While automatic OS updates are on, its System view warns about it and offers to turn them off (System › Turn off automatic updates), so you choose when an update happens and can have SSH or a computer at hand.

## Building the package

```sh
scripts/prepare-wails-fork.sh          # once
(cd frontend && npm ci)                # once, for the shared frontend logic
scripts/remarkable/package.sh          # build/remarkable/remanager/ and remanager-appload-aarch64.tar.gz
scripts/remarkable/build-apk.sh        # build/remarkable/remanager-appload-<version>.apk, unsigned, for sideloading
```

`package.sh` builds the static backend, compiles the QML into `resources.rcc` with Qt's `rcc`, and checks that the result loads the way AppLoad loads it. The published package is built from `packaging/vellum/remanager-appload/VELBUILD` by the Vellum repository's `vbuild`, with a release tarball as its source.

## Tested

`go test -tags integration -run 'TestPortInstall' .` installs the package with the real Vellum on the fake tablet, which starts without Vellum (`FAKE_VELLUM=off`), on a 3.29 OS so that AppLoad's OS constraint holds:

- **path 1:** reManager's `BootstrapVellum` over SSH, then the sideload;
- **path 2:** `bootstrap.sh --offline`, with checksums verified, then the sideload;
- **path 3:** a simulated OS update (`vellum reenable status` says `needed`), then `vellum reenable`.

After each, the app directory is checked, and its installed backend is started the way AppLoad starts it and answers. It sees itself and AppLoad installed.
