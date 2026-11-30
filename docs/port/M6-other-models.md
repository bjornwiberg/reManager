# M6: other models

| Model | Device type | Architecture | Screen |
|---|---|---|---|
| Paper Pro | `rmpp` | aarch64 | 1620 × 2160 |
| Paper Pro Move | `rmppmove` | aarch64 | 954 × 1696 |
| Paper Pure | `rmppure` | aarch64 | not known here |
| reMarkable 2 | `rm2` | armv7 | 1404 × 1872 |
| reMarkable 1 | `rm1` | armv7 | 1404 × 1872 |

Device types are remarkable-go's (`device/device.go`). Screens are from AppLoad's `parseAspectRatioAndWidth` and the models' specifications.

## armv7 (reMarkable 1 and 2)

- `scripts/remarkable/build-backend.sh <out> arm` builds the backend with `GOARCH=arm GOARM=7`, static, about 17.6 MB. `scripts/remarkable/package.sh <dir> arm` builds `remanager-appload-armv7.tar.gz`, and `build-apk.sh <dir> armv7` its apk.
- The recipe lists `arch="aarch64 armv7"` with one release tarball per architecture, picked in `unpack()` by `$CARCH`, as AppLoad's own recipe does.
- `scripts/remarkable/test-armv7.sh` runs the armv7 builds under emulation (`arm32v7/alpine`): the tests of `internal/localssh`, `internal/appload` and `internal/detach`, and the backend answering through `appload-mock`. All pass. `detach` already parses cgroup v1 (`name=systemd` and controller hierarchies), which older kernels mount.
- **Careful with Docker:** `docker run --platform linux/arm/v7 alpine:3` replaces the host's local `alpine:3` tag with the armv7 image, and everything built `FROM alpine:3` afterwards is armv7 under emulation. The fake tablet then installs armv7 Vellum, and the aarch64 package becomes "uninstallable". That happened once during this work; the tag was restored with `docker pull --platform linux/arm64 alpine:3`. The script uses `arm32v7/alpine`, an armv7-only repository, to avoid it.

## Screens

AppLoad gives the app the whole screen (`aspectRatio: "auto"`). The frontend scales the mockups' sizes (810 × 1080) by the tighter of width and height, `u = min(width / 810, height / 1080)`, with a floor of `88 / 52`, so touch targets never fall under 88 px:

- On the Paper Pro (u = 2) and the reMarkable 1 and 2 (u = 1.73), the layout is the mockups' at another size.
- On the Paper Pro Move, the floor applies (u = 1.69). The layout fills a narrower logical width (564 instead of 810), which it can because it is built from anchors, flows and proportional grids. Discover shows two category chips with the rest behind **More**, as in the mockups, so the chips keep to two lines and the list keeps three rows a page.

### Landscape

If the tablet is turned, the window is wider than tall. Scaling by width alone made everything too big to fit (one mod row a page), so the scale also looks at height, and when the logical height is under 900 and the width at least 900 (`Theme.landscape`) the views put more on each line:

- the header has Mods | System between the title and Close;
- the tabs share a line with search, and Sort shares one with the chips (as many category chips as fit);
- a mod row has its downloads and age on the name's line;
- System shows two columns (attention above the device, maintenance beside them), and on the Move, where that is still too tall, attention and the device side by side with maintenance on a second page;
- mod details have Back beside the name, the actions beside Overview | Changelog, and the six facts on one line.

The Paper Pro in landscape (logical height 958) keeps the upright layout, wider. The Move in landscape is 564 logical units high, room for two mod rows a page, not three.

Whether AppLoad turns its window with the tablet has not been checked: the frontend follows whatever size it gets, at start and when it changes.

`tst_devices.qml` renders the whole frontend at each model's screen and checks:

- the device name;
- Close is at least 88 px high;
- at least three mod rows a page;
- no named item ends past the right edge, in Mods and in System;
- the last row of a page ends above the pager;
- the last item of each System block is on screen (on its page when the view pages);
- in mod details, the project link and the start of the README are on screen.

It passes for all four sizes upright and for the Paper Pro, reMarkable 2 and Move in landscape (two rows a page for the Move). `test_rotation` resizes one window between landscape and upright and checks the layout follows; it caught Sort left past the right edge after turning back, because clearing a QML anchor leaves the item where the anchor put it. `scripts/remarkable/screenshots.sh` renders the Paper Pro, the Move, and the three landscape sizes.

Two smaller fixes came out of this: the pager's buttons were 48 units (81 px at the floor) and are now 52, and list rows show one line of description so every row has the height the page count assumes (a two-line description on the Move made the third row run into the pager).

It also caught a bug: the frontend's name table had `rmppm` for the Move, but remarkable-go's type is `rmppmove`.

## Not verified

- The Paper Pure's screen size: the layout adapts to any width and height, but it has not been rendered at the Pure's exact size.
- AppLoad on the rM1 and rM2: the fake tablet runs the host's architecture, so the armv7 package was built and its binaries run under emulation, but it was not installed through Vellum on an armv7 fake tablet.
- Real devices: see the smoke test in [M5-packaging.md](M5-packaging.md), to repeat on a reMarkable 2 and a Paper Pro Move.
