# veManager: user guide

veManager manages your reMarkable's mods on the reMarkable itself: browse the Vellum catalog, read about a mod, stage installs, removals and upgrades, and apply them. It is an [AppLoad](https://github.com/asivery/rm-appload) app, based on [reManager](https://github.com/rmitchellscott/reManager) (which runs on a computer or phone) but a separate project. To install it, see [INSTALL.md](INSTALL.md).

*The screenshots are rendered from the app with demo data, at half size.*

## Contents

- [Opening and closing](#opening-and-closing)
- [Discover](#discover)
- [A mod's details](#a-mods-details)
- [Staging and applying changes](#staging-and-applying-changes)
- [Installed and Upgrades](#installed-and-upgrades)
- [Following developers](#following-developers)
- [System](#system)
- [Snapshots and automatic rollback](#snapshots-and-automatic-rollback)
- [Searching and the keyboard](#searching-and-the-keyboard)
- [On e-ink](#on-e-ink)
- [Sleep, Wi-Fi and closing the app](#sleep-wi-fi-and-closing-the-app)
- [After an OS update](#after-an-os-update)
- [Troubleshooting](#troubleshooting)

## Opening and closing

Open **AppLoad** from the sidebar in My files and tap **veManager**. If it is not listed after an install or upgrade, tap **Reload** at the top right of AppLoad first.

Close it with **Close** at the top right, or swipe down about a centimetre from the middle of the top edge. Changes being applied carry on after you close it; see [Sleep, Wi-Fi and closing the app](#sleep-wi-fi-and-closing-the-app).

The top of every screen has the tablet's model, **Mods | System**, and **Close**. In landscape, Mods | System sits between the title and Close.

## Discover

<img src="screenshots/discover.png" width="280" alt="Discover's Overview"> <img src="screenshots/all.png" width="280" alt="All mods as cards">

**Discover** shows what the catalog offers. Its chips choose what to show:

- **Overview**: rows that scroll sideways:
  - **From developers you follow**: their new mods (see [Following developers](#following-developers));
  - **Popular this month**;
  - **Recently added**;
  - **Developers**, most downloaded first.

  Each row has **See all**, which opens the full list sorted to match (popular, newest, or all developers).
- **All**, **Starred** (mods you starred), and a chip per category, biggest first.
- **More ▾**: the remaining categories, with their counts. While one of them is shown, More stays highlighted.

Above each list is its name (ALL MODS, a category, MODS BY …) with:

- **Sort ▾**: Popular, Downloads; Newest, Updated; A–Z.
- **Cards / list**: the icon to the right of Sort switches between cards and a list. The choice is shared by Discover, Installed and Upgrades. Cards are at least a third of the width: one column on a Paper Pro Move, two on a Paper Pro upright, three on its side.

A **back link** above the name (‹ Overview, ‹ All developers) returns to where a See all or a developer came from.

Each mod shows its name, category, description, developer, downloads and age, a **☆** to star it, and its action:

| You see | It means | Tapping it |
|---|---|---|
| **+** | not installed | stages an install |
| **Installed** | installed (in Discover) | — (remove it from Installed) |
| **This app** | veManager itself | — (removed over SSH only) |
| **✕**, solid inner frame | staged to be installed or upgraded | takes it out of the changes |
| **✕**, dashed inner frame | staged to be removed | takes it out of the changes |
| **Conflicts** | conflicts with a mod installed or staged | — (its details say which) |
| **Other models**, **Needs OS 3.29** | does not suit this tablet | — |

<img src="screenshots/incompatible.png" width="280" alt="Incompatible mods, last and dimmed">

**Mods that do not suit this tablet** come last, behind **› N incompatible**. Tap it to show them, dimmed and with their reason; the list keeps its place.

## A mod's details

<img src="screenshots/details.png" width="280" alt="A mod's details">

Tap a mod to open its details:

- **Back** at the top left; the project's address and **QR** at the top right. The QR code opens the project on a phone.
- The name, developer and description; the action (**Add**, **Remove**, or **Don't install / Don't remove / Don't upgrade** when staged), **Donate** (as a QR code) when the mod has a donation link, and **☆**.
- **Overview**: version (the installed one, if installed), updated, licence, status, downloads, OS range; then **Compatibility** (works on this tablet, or why not), models, dependencies (installed, will be installed, or the alternatives that provide one), conflicts (marked when installed) and categories; then the mod's README. Tap a paragraph with a link to see the link as a QR code.
- **Changelog**: its releases.

<img src="screenshots/own-details.png" width="280" alt="A sideloaded mod's details">

A mod that is installed but **not in the catalog** (sideloaded, as veManager itself until it is in the index, or no longer listed) shows what Vellum has installed: version, licence, installed size, description, project and dependencies. veManager's own page also shows its README.

## Staging and applying changes

<img src="screenshots/changes.png" width="280" alt="The staged changes"> <img src="screenshots/applying.png" width="280" alt="Applying"> <img src="screenshots/prompt.png" width="280" alt="A question during an install">

Changes are staged first and applied together, as in reManager on a computer.

1. **Stage**: tap **+** (install), the trash icon in Installed (remove), or **Upgrade** in Upgrades. A staged mod shows **✕** and an inner frame, solid for an install or upgrade and dashed for a removal; tap ✕ to take it out again.
2. veManager works out what Vellum would do: mods added automatically (dependencies), questions to answer (which of several alternatives to install, optional companions), and conflicts. The bar at the bottom says how many changes there are and what they are.
3. **Show** opens the list to review: each requested change framed, with ✕ to take it out; what is added automatically; questions; conflicts; **Clear all** and **Apply**. Or tap **Apply** in the bar straight away.
4. **Applying** shows each mod's progress. Some mods ask a question while installing, such as how to start the interface after rebuilding the hashtable; answer it, or close the app and the default answer is used. **Stop** cancels the current step and skips the rest; what finished stays applied.

The interface restarts once at the end when a mod needs it. Afterwards, reopen veManager: a banner at the top shows the result (**Changes applied**, or what failed). **Retry** applies what is left again.

## Installed and Upgrades

<img src="screenshots/installed.png" width="280" alt="Installed"> <img src="screenshots/upgrades.png" width="280" alt="Upgrades">

- **Installed** lists every installed mod, with the trash icon to stage its removal.
- **Upgrades** lists mods with a newer version (from → to), **Upgrade** for one and **Upgrade all**. Upgrades join the same list of changes as installs and removals.

Both have the cards / list switch.

## Following developers

<img src="screenshots/follow.png" width="280" alt="From developers you follow">

**Follow** a developer (on their card in Overview or All developers, or on their MODS BY … page) to hear about their new mods: a mod they release after you followed them appears in **From developers you follow** at the top of Overview, and the **Discover** tab shows how many are waiting. Only mods that are new since you followed, not installed, and suit your tablet appear there. Adding or starring one from that row marks it as seen. Tap **Following** to stop.

Follows are kept on the tablet (`/home/root/.config/veManager/follows.json`), apart from reManager on a computer or phone.

## System

<img src="screenshots/system.png" width="280" alt="System">

- **Needs attention**: shown while automatic OS updates are on, as an OS update turns mods off (see [After an OS update](#after-an-os-update)).
- **Status**:
  - **Automatic OS updates**: On or Off, with **Turn off** / **Turn on**.
  - **reMarkable OS**: your version and the newest reMarkable offers, and whether your installed mods have builds for it: "Your 31 mods already work on OS 3.29.1.0", or "3 mods won't work on OS 3.29.1.0 and must be removed first". **Review** lists which. Installing the update is done in the tablet's Settings › Software.
  - **Hashtable**: Current, or Needs rebuilding, with **Rebuild** (the interface restarts).
- **Device**: model, whether the interface runs with mods, time zone.
- **Maintenance**: Restart interface, Rescan library, Reset sleep screen, Set time zone, and Run mod commands (the commands mods offer, such as starting with or without mods).
- **Safety**: automatic rollback on or off, and the snapshots to restore (see [Snapshots and automatic rollback](#snapshots-and-automatic-rollback)).

The view scrolls when it is taller than the screen; in landscape it has two columns.

## Snapshots and automatic rollback

<img src="screenshots/safety.png" width="280" alt="System's Safety section: automatic rollback and the snapshots">

veManager keeps a **known good set** of mods to go back to.

- **Before every change** it applies, veManager takes a **snapshot**: which mods are installed, at which versions, with the package files needed to put exactly that set back. It downloads each version's signed file from Vellum, or, if Vellum no longer has that build, rebuilds it from the installed files. Their storage is sized automatically, with nothing to set: room for three times the size of your mods, at least 500 MB, and never more than a tenth of the tablet's free space (System › Safety › Snapshot storage shows the figures). A mod that does not fit is not saved and comes from Vellum on a restore, possibly as a newer build.
- **After the change**, it watches the interface for 3 minutes. If the interface crashes twice (or hangs, which the tablet treats as a crash), the changes broke it: veManager starts the interface without mods, **puts back the mods from before**, and starts it with mods again, before the tablet's limit of 4 failed starts sends it to emergency mode. The banner says **Changes undone** and why. If the interface stays up, that set becomes the **known good** snapshot (★).
- **System › Safety** lists the snapshots. **Restore…** shows what would change (versions, mods added or removed) and then puts that set back. **Take snapshot** saves the set you have now. **Automatic rollback** can be turned off.
- A snapshot that matches the mods you have says **your mods now**; there is nothing to restore from it. Snapshots leave out Vellum itself (it updates itself), so a change that only upgraded Vellum gives two snapshots that look the same.
- **Restoring keeps your snapshots**, including newer ones, and first saves the mods you have as **Before restoring**, so a restore can be undone by restoring that one. Delete snapshots you no longer want with the trash icon.
- Snapshots are only restored on the OS version they were taken on; after an OS update, older ones are marked **other OS version**.

### What a rollback looks like

1. **Saving your mods first.** Applying starts with a snapshot of the mods you have; the first one takes a few seconds per mod, later ones only save what changed.
2. **Checking the interface.** After the changes, veManager watches the interface for 3 minutes. The banner says **Checking the interface after the changes**, and anything else you stage waits: Apply is greyed out until the check has finished. So are restoring, deleting and taking snapshots, and turning automatic rollback on or off: System › Safety says it is locked, why, and how long is left, so nothing gets in the way of a rollback.
3. **Undoing the changes.** If the interface crashes twice (or hangs, which the tablet treats as a crash), veManager acts before the tablet's limit of 4 failed starts sends it to emergency mode: it starts the interface without mods, puts back your mods from before, and starts it with mods again.
4. **The result.** The banner says **Changes undone** and why; tap it for the details.

<img src="screenshots/rollback-saving.png" width="200" alt="Saving the current mods first"> <img src="screenshots/rollback-checking.png" width="200" alt="Checking the interface after the changes"> <img src="screenshots/rollback-blocked.png" width="200" alt="Apply waits while the interface is checked"> <img src="screenshots/rollback-undoing.png" width="200" alt="Undoing the changes after two crashes"> <img src="screenshots/rollback-undone.png" width="200" alt="The banner: Changes undone, and why">

When the interface stays up instead, the changes are kept and that set becomes your **★ known good** snapshot:

<img src="screenshots/rollback-healthy.png" width="200" alt="The interface works with the changes; this set is now the known good one">

**With launcherctl** (installed with `launcherctl-appload` or `launcherctl-oxide`), launcherctl decides which launcher runs the interface, and veManager goes through it for every start, stop and restart (a restore, a rollback, System › Restart), never xovi's scripts directly, so your chosen launcher stays in charge. How the check after changes watches the interface follows what launcherctl reports, not the launcher's name:

- **A launcher that is xochitl itself** (`appload`, `none`): veManager counts xochitl's crashes, as without launcherctl. Its rollback acts after two crashes, before launcherctl's own failure handler would switch to stock xochitl.
- **A launcher that runs xochitl with mods as an app** (oxide with `oxide-xovi`, whose app is called `xovi`, or any other launcher that lists a `xovi` app): veManager restarts that app with `launcherctl stop-app xovi` and `start-app xovi` so the changes load, then checks `launcherctl list-running-apps` for 3 minutes. Such a launcher does not restart an app that stops, so veManager starts it once more; if it stops again, the changes are undone. A restore starts the app again after restarting the launcher. (Closing the xovi app twice yourself within those 3 minutes looks the same.)
- **A launcher that runs no mods** (no `xovi` app): there is nothing to watch, and System › Safety says so. Snapshots and restoring them still work.

What it does not cover: settings and files mods write after they are installed, changes made outside Vellum, and a mod that breaks part of the interface without crashing it. Restore by hand for those.

**When the interface does not come back** and veManager cannot be opened, the same snapshots work over SSH:

```sh
/home/root/xovi/exthome/appload/vemanager/backend/entry snapshot list          # * marks the known good one
/home/root/xovi/exthome/appload/vemanager/backend/entry snapshot show last      # what restoring would change
/home/root/xovi/exthome/appload/vemanager/backend/entry snapshot restore known-good
```

## Searching and the keyboard

Tap **Search mods…** and type: the current tab lists what matches, by relevance. The keyboard covers the bottom of the screen, where Apply is, so it closes when you tap Enter, ✕ in the search field, anywhere outside the field, or scroll, and when you change tab or open a mod.

## On e-ink

- Lists scroll; a flick stops soon and does not bounce, so the screen redraws as little as it can. After a scroll, a page change or a new screen, veManager asks the tablet to clear leftover traces (ghosting) in the background, as the tablet's own screens do. A 5-finger tap (with the ghostbuster mod) clears the whole screen.
- The layout follows the screen: upright or on its side, on every model.

## Sleep, Wi-Fi and closing the app

- **Closing the app** does not stop changes being applied: they carry on, and the result is shown next time. veManager's background part stops when the app closes with nothing running, or once the changes have finished.
- **The tablet stays awake** while changes are applied. Putting it to sleep with the power button can cut a download off. If that happens, the changes fail with "The network went away during a download…", or "Nothing happened for a long time…" if something waits for good. Check Wi-Fi and tap **Retry**.
- **After the tablet wakes**, a catalog older than an hour is refreshed by itself. The refresh button beside the search field does it any time.

## After an OS update

An OS update turns xovi off, and every mod with it, veManager included, until mods are re-enabled. Your files and mods stay; they just do not load. To turn them back on:

- over SSH: `vellum reenable`
- or **Reenable** in reManager on a computer or phone.

Keep automatic OS updates off (System › Automatic OS updates › Turn off) to choose when an update happens, and check System › reMarkable OS first to see whether your mods have builds for it.

## Troubleshooting

- **The app is not in AppLoad**: tap **Reload** in AppLoad; if still missing, restart the interface over SSH: `systemctl restart xochitl`.
- **An update to veManager does not show**: close veManager with **Close**, tap **Reload** in AppLoad, open it again.
- **Discover is empty**: check Wi-Fi and tap the refresh button beside the search field.
- **Something failed**: the result banner and the Applying screen say what. Over SSH, `/run/vemanager/backend.log` (until the next reboot) and `/home/root/.config/veManager/logs/` have details.
- **The interface does not come back after an install**: veManager normally undoes the changes by itself (see [Snapshots and automatic rollback](#snapshots-and-automatic-rollback)). If not, over SSH: `/home/root/xovi/exthome/appload/vemanager/backend/entry snapshot restore known-good`, or remove the last mod you installed with `vellum del <name>`.
- **Remove veManager**: over SSH, `vellum del vemanager`. veManager does not remove itself: its card says **This app**, and changes that would take it out with something it needs (AppLoad, xovi) cannot be applied. AppLoad and your other mods stay.
