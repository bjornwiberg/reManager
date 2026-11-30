# M4: the QML frontend

## Layout

```
remarkable/
  qml/
    Main.qml              root: signal close, unloading(); the shell, views, dialogs
    Backend.qml           the protocol (docs/port/M2-backend.md): calls by id, events, hello, parts both ways
    AppState.qml          what the views show: loads from the backend, follows its events, holds the staged plan
    components/           Theme (scale u = width / 810), Button, IconButton, Icon (Canvas, the mockups' 24 px set), Segmented, Tabs,
                          Chip, Pager, SearchField, ModRow, ChangesBar, Dialog, QrCode, Label
    views/                ModsView (Discover: Overview / All / Starred / categories, Installed, Upgrades), PagedMods, SystemView,
                          ModDetailsView (Overview, Changelog), ChangesView (review), ApplyingView
    js/plan.mjs           the desktop's staged-changes rules (ModsTab.tsx, InstallQuestionDialog.tsx)
    js/catalog.mjs        categories, filter and sort (sorting and relevance from the desktop's search.ts), overview, paging
    js/markdown.mjs       README as plain blocks; links kept for QR codes, images as alt text
    js/qr.mjs             QR encoder (byte mode, level M, versions 1-10), no dependency
    lib/*.mjs             generated from frontend/src/lib by scripts/remarkable/gen-qml-lib.sh (not committed)
  tests/                  Qt Quick Tests, a mock net.asivery.AppLoad module, FakeBackend, fixtures
  tools/                  Dockerfile (Qt 6 + zbar), check-qr.py, screens/ (screenshot renderer)
```

## How it fits the backend

- **One protocol.** Every service call goes through `Backend.call("Service.Method", args, onResult, onError)` with the arguments in `frontend/bindings`. Events arrive as the desktop's Wails events.
- **Applying runs in the backend.** The desktop sequences a plan's phases from the frontend. Here the frontend builds the request (`plan.mjs` `applyRequest`) and calls `Backend.ApplyPlan`. It shows progress from `plan:phase`, `op:progress` and `op:output`, and the end from `plan:done`. A frontend opened later picks a running plan up from `Backend.Status`, and shows the last result from `Backend.LastPlan` until dismissed (`Backend.ClearLastPlan`).
- **Closing.**
  - The Close button calls `root.close()`. When something runs, it first asks "Close, keep installing" or Stay.
  - `unloading()` calls `terminate()` only when nothing runs, so the backend finishes a plan with no frontend.
  - AppLoad's swipe gesture also ends in `unloading()`, so it behaves the same. Both paths are tested.
- **Questions during an operation** (`op:prompt`) are shown with the request's own actions, its primary action filled. If no frontend is attached, the backend gives the default answer itself (M3/M4 backend).
- **Links** (project, Donate, README links) are plain text. Tapping one shows a QR code to scan with a phone. README images and badges show their alt text.

## Logic shared with the desktop

`scripts/remarkable/gen-qml-lib.sh` bundles `version`, `search`, `updates`, `format`, `followFeed`, `modsStatus`, `errorMessages` and `timezones` from `frontend/src/lib` into ES modules with esbuild (already a dev dependency). QML imports them (`import "lib/format.mjs" as Format`). The desktop's vitest suite keeps testing that code; the QML tests check that it loads and works in Qt's JavaScript engine.

The staged-changes logic lives in React hooks and effects in `ModsTab.tsx`, so it could not be shared as code. `plan.mjs` ports its rules as plain functions:

- staging and its refusals, with the desktop's messages;
- provider and gate answers, and pruning answers that no longer apply;
- resolving installs (`GetInstallChoices`, then `SimulateInstall` without the mods still waiting on an answer) and removals (`SimulateUninstall`, install first);
- the Changes bar text ("1 removal · 2 upgrades · 4 installs");
- the phases' inputs.

`tst_plan.qml` pins each rule.

## E-ink

- Black on white. No animations, shadows or gradients; dialogs cover the page in solid white.
- Touch targets of at least 44 px at the mockups' scale, which is 88 px on the Paper Pro.
- Lists and the README page instead of scrolling: rows per page follow the space.
- Color never carries meaning: state is in words ("Added", "Removing", "Working…", "Failed") and in border weight.

## Tests

`scripts/remarkable/test-qml.sh` runs the Qt Quick Tests headless in Docker (Qt 6, `QT_QPA_PLATFORM=offscreen`), then decodes every QR code they drew with zbar. Current result: 66 passed, plus 5 of 5 QR codes decoded.

| File | What |
|---|---|
| `tst_backend.qml` | ids and out-of-order results, errors, `null` results, events and hello, parts in and out (64 KiB, never splitting a surrogate pair), terminate, bad messages |
| `tst_plan.qml` | the staged-changes rules above, and resolution against a scripted backend |
| `tst_markdown.qml` | headings, lists, code, links, images and badges, HTML, bare URLs, paging |
| `tst_qr.qml` | byte capacities equal ISO/IEC 18004's table for versions 1-10; codes rendered for zbar (version 7 with version information, UTF-8 with an emoji) |
| `tst_app.qml` | the whole frontend against `fixtures/demo.json`, responses recorded from the real services in demo mode (`TestWriteQMLFixtures`) |

`tst_app.qml` covers the user's flows end to end in QML:

- loading the tablet and the catalog;
- staging an install and a removal from the lists;
- a gate question holding Apply until answered;
- a conflict blocking Apply;
- applying through `Backend.ApplyPlan`, with progress and the result, and Done clearing it;
- a failed plan keeping the changes for Retry;
- resuming a running plan;
- closing when idle (the backend stops) and while applying (it keeps going);
- answering a prompt;
- turning off automatic updates from System;
- mod details with the README and a project QR code;
- Upgrade all;
- stars.

`scripts/remarkable/screenshots.sh <dir>` renders the main screens at the mockups' 810 × 1080 for comparison.

The handover asks for AppLoad's PC emulator. I used Qt Quick Test with a mock of AppLoad's `AppLoad` element instead, which copies its API from AppLoad's source. It runs headless in Docker with nothing to build, and the fake backend replays recorded responses. The real AppLoad is exercised in M5 on the tablet.

## Deviations from the mockups

- **Discover follows desktop reManager more closely than the mockups**, after the first runs on a Paper Pro: cards by default with a list toggle; a heading over each list with Sort as a grouped menu; More as a menu of the other categories, highlighted while one of them is shown; and an Overview of rows that scroll sideways (from developers you follow, popular this month, recently added, developers), each with See all, leading to All developers and a developer's mods with Follow.

- **The lists and the README scroll** instead of paging, after the first runs on a Paper Pro. As xochitl's own screens do, nothing flashes the whole screen: a scroll, page turn or view change asks the framebuffer for its background ghost removal (`EPFramebuffer.scheduleGhostRemoval`, `components/Eink.qml`); only where that is missing does a page turn or view change ask GhostBuster for a full clear. The System view and the time-zone list still page.

- **No Settings button in the header.** The desktop's settings (proxy mode, theme, update checks) are not in v1.
- **No "Repair Vellum" in System.** Bootstrap and cleanup of Vellum are not v1 methods, and the app runs only when Vellum works.
- **"Change sleep screen" is "Reset sleep screen".** Setting one needs a picture on the tablet and a way to pick it, which v1 does not have.
- **System tells you about `vellum reenable` before an OS update, not after.** The handover asks for an "After an OS update" section (M5b, path 3), but after an update xovi is off and this app cannot open, so nobody could read it there. The "automatic OS updates are on" banner says it instead, beside the button that turns them off.
- **The Changes bar text follows the desktop's order** (removals, upgrades, installs). The mockup reads "4 installs · 1 removal".

## Open for the tablet (M5)

- Qt version: the tests run on Qt 6.11, and the Paper Pro's Qt is older. The QML uses only long-standing QtQuick types (Rectangle, Text, TextInput, MouseArea, Canvas, positioners, Repeater) and ES modules (Qt 6). The smoke test will tell.
- The search field needs a keyboard. AppLoad has a virtual keyboard for windowed apps; whether a fullscreen QML app gets one is to be seen on the tablet.
- Fonts: the tablet's default font is used. The tests render with DejaVu.
