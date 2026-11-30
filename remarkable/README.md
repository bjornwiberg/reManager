# reManager on the tablet

Browse, install, remove and upgrade mods on your reMarkable itself, without a computer or phone. It is [reManager](https://github.com/rmitchellscott/reManager)'s mod manager as an [AppLoad](https://github.com/asivery/rm-appload) app, using the same Vellum and the same catalog.

![Discover](https://raw.githubusercontent.com/bjornwiberg/reManager/appload-v1.0.0/docs/port/screenshots/all.png)

## What it does

- **Discover:** an overview of popular and recently added mods and their developers; every mod by category, starred or by developer, as cards or a list, sorted by popularity, downloads, date or name; search.
- **Details:** what a mod does (its README), version, licence, compatibility with your tablet and OS, dependencies, conflicts and categories; project and donation links as QR codes to open on a phone.
- **Changes:** stage installs, removals and upgrades, review them, then apply them in one go. Dependencies, alternatives and conflicts are worked out first, as in reManager on a computer.
- **Follow** developers to see their new mods at the top of Discover.
- **System:** the tablet's model and OS, restart the interface, rescan the library, reset the sleep screen, set the time zone, run mod commands, and turn automatic OS updates off.

Changes carry on if you close the app, and through the interface restarts some mods need; the result is shown next time you open it.

## Opening it

Open **AppLoad** from the sidebar in My files and tap **reManager**. Close it with **Close**, or swipe down from the middle of the top edge.

## After an OS update

An OS update turns mods off, this app included, until they are re-enabled: run `vellum reenable` over SSH, or use **Reenable** in reManager on a computer or phone. While automatic updates are on, the System view says so and offers to turn them off.

## Good to know

- The tablet stays awake while changes are applied; putting it to sleep with the power button can cut a download off. If that happens, the app says so and **Retry** applies the changes again.
- The first target is the reMarkable Paper Pro; the Paper Pro Move and the reMarkable 1 and 2 are supported too.

## Licence and credits

GPL-3.0, as reManager. reManager is by Mitchell Scott ([rmitchellscott/reManager](https://github.com/rmitchellscott/reManager)); AppLoad is by asivery. This port lives on the `port/appload` branch; how it works is in [docs/port](https://github.com/bjornwiberg/reManager/tree/appload-v1.0.0/docs/port).
