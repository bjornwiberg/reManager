# M7: snapshot, rollback and restore (design for veManager 1.2.0)

Status: **built in 1.2.0.** Two changes from the proposal, found on the Paper Pro: `vellum fetch` of an exact version fails in the solver, so the signed file is downloaded by its address on Vellum's server instead; and when that build is gone (rebuilt), the package is rebuilt from the installed files with `apk mkpkg`, which makes every installed version restorable. With launcherctl (1.2.1), the interface is stopped and restarted through it (`stop-launcher` then stock `none start`; `restart-launcher`), and (1.2.2) automatic rollback watches what launcherctl reports: xochitl's restarts when the launcher is xochitl itself, or the `xovi` app through `list-running-apps` (restarted with `stop-app`/`start-app`) when the launcher runs mods as an app, as oxide does with `oxide-xovi`. A restore is judged by its result: apk can exit with an error for an unrelated script while the set came out right. The world file is committed with `apk.vellum --root /home/root/.vellum --install-root / --no-logfile add`, the options vellum itself uses.

Vellum's review of the package ([vellum#429](https://github.com/vellum-dev/vellum/pull/429)) raised that an on-tablet package manager without a "known good set" is risky. The worst case is a mod that stops the interface from starting: veManager runs inside that interface, so it cannot be reached to undo the change. This milestone gives veManager a known good set it can always go back to, automatically when an apply breaks the interface, and by hand from the app or over SSH.

## What we know

From Vellum's source (vellum-cli 0.3.1, its apk-tools 3.0.3 fork) and a read-only look at the Paper Pro (OS 3.28, 2026-12-02):

- **Vellum has no snapshot or rollback.** Its state is `/home/root/.vellum` (world file `etc/apk/world`, installed db `lib/apk/db/installed`). `vellum add` empties the apk cache after every install (`apk cache purge`), and there is no transaction log, so old package files are not kept.
- **The index keeps old versions, but only the newest build of each** (CI deletes lower `-rN` builds). An exact restore therefore needs the package files saved at snapshot time; the index is only a fallback.
- **`vellum add name=ver` works** but leaves the pin in the world file; installing a local `.apk` pins it to that file (`name><Q1…>`). A restore has to put the world file back afterwards.
- **`apk fetch` is available** through Vellum's apk (`/home/root/.vellum/bin/apk.vellum`), so exact package files can be saved.
- **Space:** `/home` has 44 GB free; Vellum's state is 79 MB and `/home/root/xovi` 129 MB. The root filesystem is 91% full, so nothing goes there.
- **How the interface is supervised** (`/usr/lib/systemd/system/xochitl.service` plus its drop-in): `Restart=on-failure`, `WatchdogSec=60`, `StartLimitBurst=4` in `StartLimitIntervalSec=600`, then `OnFailure=emergency.target`. So:
  - a crash *and* a hang (no watchdog ping for 60 s) both count as a failure and restart xochitl;
  - the 4th failure in 10 minutes sends the tablet to emergency mode. **Rollback has to act before that.**
- **Mods are switched on by `xovi/start`**, which mounts a tmpfs drop-in with `LD_PRELOAD=/home/root/xovi/xovi.so` and restarts xochitl. The mount does not survive a reboot, so after a reboot the interface starts without mods. `xovi/stock` starts it without mods on purpose.
- **Outside apk's view:** files mods write later in `exthome/`, units some mods copy to `/etc/systemd/system`, launcher state, and the hashtable (which depends on the OS version, not the mod set). Install and remove scripts run again during a restore.

## Design

### Snapshots

A snapshot is the installed set at one moment, with the package files needed to bring it back exactly.

```
~/.config/veManager/snapshots/
  store/<name>-<version>.apk                 package files, shared by all snapshots (each version saved once)
  2026-12-02T10-15-00Z-pre-apply/
    manifest.json                            created, reason, OS version, device, Vellum version, healthy, known-good
    world                                    copy of etc/apk/world
    installed.json                           [{name, version}] of every installed package (not remarkable-os or the device package)
```

- **When:** automatically before every apply (before the first Vellum call), and by hand ("Take snapshot").
- **Package files:** for each installed package, `apk fetch` its exact version into `store/` unless it is already there. Usually only what changed since the last snapshot is downloaded. Sideloaded packages are copied from their file if Vellum still has it, else marked "not restorable exactly". Packages above 50 MB (tailscale, entware and similar) are not saved and come from the index instead. The store has a total cap (default 500 MB).
- **Keeping:** the last 5 pre-apply snapshots plus the known good one. The oldest go first, never the known good one; files in `store/` no snapshot uses are deleted.
- **Known good:** after an apply passes the health check below, its result becomes the known good set (a snapshot taken right after, marked healthy). "Mark as known good" does it by hand.
- **Fetch failures** do not block an apply. The snapshot is kept with what it has, and the app says which packages could not be saved.

### Restore

Same OS version and device only: after an OS update, older snapshots are shown but not restorable (their packages may not suit the OS). Steps, run by the daemon as one operation with progress, as an apply is:

1. Work out the difference (to add, to remove, to change version) and show it. Run it through apk's `--simulate` first; stop if that fails.
2. Start the interface without mods (`xovi/stock`), so a broken mod cannot crash it during the restore.
3. Remove what the snapshot does not have (`vellum del …`).
4. Install what is missing or at another version. For each package, the first that works: the saved file in `store/`, the exact version from the index, any build of that version (`name~version`), the newest (with a warning in the result).
5. Put the snapshot's world file back, then let apk reconcile (`apk add` with no packages), which drops the pins from step 4.
6. Start mods again (`xovi/start`) and run the health check.

### Health check and automatic rollback

The daemon already survives interface restarts ([M3](M3-surviving-restarts.md)), so it watches the interface itself after every apply that restarts it:

- **Healthy** when, 3 minutes after the restart, xochitl is active, its restart count (`NRestarts`) has not grown, and it has mods loaded (`LD_PRELOAD` with xovi.so in its environment) when mods were on before. 3 minutes covers the 60 s watchdog twice.
- **Broken** when xochitl fails twice in that window (restart count +2), or is not active at the end. On the first sign, the daemon:
  1. clears the failure counter (`systemctl reset-failed xochitl`), so the start limit is never reached;
  2. starts the interface without mods (`xovi/stock`), which stops the crash loop;
  3. restores the pre-apply snapshot (steps 3 to 6 above);
  4. checks again. If it is still broken, it leaves the interface running without mods and says so.
- The result is kept like any apply's result and shown next time veManager opens: "The interface did not start after your changes, so veManager put back your previous mods (snapshot of 10:15). Mods: … were not installed."
- A mod that breaks only part of the interface without crashing or hanging it is not detected. That case is covered by restoring by hand.

**When the tablet reboots anyway** (power button, emergency mode): the interface comes back without mods, because xovi's mount is gone. The daemon is gone too. The apply's state file says it was never confirmed healthy, so the next time veManager starts it offers "Restore the snapshot from before your last changes". Proposed for a later version, not 1.2.0: a guard in `xovi/scripts/pre-start/` that refuses to start mods while an unconfirmed apply is pending (needs Vellum's maintainers' view, since it adds a file to xovi's scripts).

### Where you find it

- **App:** System › Snapshots. It lists the snapshots (date, reason, number of mods, known good) with Take snapshot, Mark as known good, and Restore…. Restore shows the difference and then runs like an apply.
- **SSH:** the backend binary gets subcommands, for when the app cannot open:
  ```
  /home/root/xovi/exthome/appload/vemanager/backend/entry snapshot list
  …/entry snapshot create
  …/entry snapshot restore <id>|known-good|last
  ```
  The user guide and INSTALL.md get a "When the interface does not come back" section with these.

## Limits

- Not a filesystem snapshot: files mods write after installing, and changes made outside Vellum, are not put back.
- Exact versions only for saved package files. Large packages and ones that could not be fetched come from the index, possibly as a newer build.
- Same OS version only.
- Hangs and crashes are caught; a partly broken interface is not.
- Restoring removes and installs packages, so their install and remove scripts run again, and it needs the network for anything not saved.

## Tests

- **Unit:** the difference, the choice of source per package, pruning, health-check decisions from fake `systemctl` output.
- **Fake tablet** (Docker): a test mod whose install makes the fake xochitl exit. Apply it, check that the daemon resets the failure counter, rolls back before the 4th failure, and reports. Also a restore across a version change, checking that no pin is left in the world file afterwards.
- **Real tablet** (with Björn's go-ahead): snapshot and restore of the current set; then the crash test with a harmless test package.

## Questions

1. Is the 500 MB / 50 MB cap right, or should saving package files be a setting?
2. Should automatic rollback be on by default (proposed: yes, with a setting to turn it off)?
3. Restore the whole set, or also offer "undo the last apply only"? Proposed: whole set, since undo-last is the same as restoring the pre-apply snapshot.
4. Raise a snapshot feature in vellum-cli itself later? That would be Björn's to propose, as Vellum does not accept agent-opened issues.

## Still to verify before building

- That a world-file restore plus a reconcile drops the pins left by local-file installs (on the fake tablet).
- That `systemctl reset-failed` during a crash loop keeps xochitl out of emergency mode (on the fake tablet's systemd stand-in, and once on the real tablet).
- How long `apk fetch` of the current set takes on the tablet, and its size (on the real tablet, read-only into a temporary folder).
