# veManager

A manager for Vellum mods that runs on your reMarkable itself: browse, install, remove and upgrade mods without a computer or phone. It is an [AppLoad](https://github.com/asivery/rm-appload) app, and uses Vellum and its catalog. It started as a port of [reManager](https://github.com/rmitchellscott/reManager) by Mitchell Scott and builds on its code, but is a separate project with its own name.

![Discover](https://raw.githubusercontent.com/bjornwiberg/veManager/appload-v1.2.2/docs/port/screenshots/all.png)

## What it does

- **Discover:** an overview of mods from developers you follow, popular this month, recently added, and developers; every mod by category, starred or by developer, as cards or a list, sorted by popularity, downloads, date or name; search. Mods that do not suit your tablet come last, with the reason.
- **Details:** what a mod does (its README), version, licence, status, downloads, OS range, compatibility with your tablet, models, dependencies, conflicts and categories; project and donation links as QR codes to open on a phone.
- **Changes:** stage installs, removals and upgrades, see them marked, review them, then apply them in one go. Dependencies, alternatives and conflicts are worked out first, as in reManager on a computer.
- **Safety:** a snapshot of your mods before every change; if the interface keeps crashing afterwards, veManager puts your previous mods back by itself. Restore any snapshot from System, or over SSH when the interface does not come up.
- **Follow** developers to see their new mods at the top of Discover.
- **System:** automatic OS updates on or off; your OS, the newest reMarkable offers, and whether your mods have builds for it; the hashtable's state and rebuild; the tablet's model; restart the interface, rescan the library, reset the sleep screen, set the time zone, run mod commands.

Changes carry on if you close the app, and through the interface restarts some mods need; the result is shown next time you open it. The full guide: [USER-GUIDE.md](https://github.com/bjornwiberg/veManager/blob/appload-v1.2.2/docs/port/USER-GUIDE.md).

## Opening it

Open **AppLoad** from the sidebar in My files and tap **veManager**. Close it with **Close**, or swipe down from the middle of the top edge.

## After an OS update

An OS update turns mods off, this app included, until they are re-enabled: run `vellum reenable` over SSH, or use **Reenable** in reManager on a computer or phone. While automatic updates are on, the System view says so and offers to turn them off.

## Good to know

- The tablet stays awake while changes are applied; putting it to sleep with the power button can cut a download off. If that happens, the app says so and **Retry** applies the changes again.
- Made for and tested on the reMarkable Paper Pro (OS 3.28); the Paper Pro Move and the reMarkable 1 and 2 are supported, tested in emulation. It runs wherever AppLoad does.

## Licence and credits

GPL-3.0. Based on [reManager](https://github.com/rmitchellscott/reManager) by Mitchell Scott (GPL-3.0); veManager is not made or supported by the reManager project, so please do not report its problems there. AppLoad is by asivery. Its code lives on the `port/appload` branch; how it works is in [docs/port](https://github.com/bjornwiberg/veManager/tree/appload-v1.2.2/docs/port).
