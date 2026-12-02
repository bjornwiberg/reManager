# veManager
<img src="docs/port/icon.png" alt="veManager icon" width="125" align="right">

A manager for [Vellum](https://github.com/vellum-dev/vellum) mods that runs on the reMarkable itself, as an [AppLoad](https://github.com/asivery/rm-appload) app: browse, install, remove and upgrade mods without a computer or phone.

- Install: [docs/port/INSTALL.md](docs/port/INSTALL.md) · latest release: [appload-v1.1.1](https://github.com/bjornwiberg/veManager/releases/tag/appload-v1.1.1)
- How to use it: [user guide](docs/port/USER-GUIDE.md) · how it works: [docs/port](docs/port/README.md)

## Screenshots

<table>
  <tr>
    <td><img src="docs/port/screenshots/discover.png" width="260" alt="Discover: an overview of popular, recent and followed mods"></td>
    <td><img src="docs/port/screenshots/all.png" width="260" alt="All mods as cards, with changes staged"></td>
    <td><img src="docs/port/screenshots/details.png" width="260" alt="A mod's details"></td>
  </tr>
  <tr>
    <td align="center">Discover</td><td align="center">All mods, changes staged</td><td align="center">A mod's details</td>
  </tr>
  <tr>
    <td><img src="docs/port/screenshots/changes.png" width="260" alt="Reviewing the staged changes"></td>
    <td><img src="docs/port/screenshots/applying.png" width="260" alt="Applying the changes"></td>
    <td><img src="docs/port/screenshots/system.png" width="260" alt="System: OS updates, hashtable, device and maintenance"></td>
  </tr>
  <tr>
    <td align="center">Changes</td><td align="center">Applying</td><td align="center">System</td>
  </tr>
</table>

<img src="docs/port/screenshots/landscape.png" width="540" alt="veManager in landscape: three cards per row">

## Based on reManager

veManager is [reManager](https://github.com/rmitchellscott/reManager) by Mitchell Scott, renamed and built for the reMarkable only: it runs on the tablet itself, and has no desktop or phone version. It reuses reManager's backend (Vellum, dependency resolution, the device services) unchanged, with a new frontend made for e-ink, so improvements to reManager's backend can be merged in. veManager is not made or supported by the reManager project, so please do not report its problems there.

## Supported tablets

reMarkable Paper Pro (tested on OS 3.28), Paper Pro Move, reMarkable 1 and 2 (tested in emulation): wherever AppLoad runs.

## Licence

GPL-3.0, as reManager.
