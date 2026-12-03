import QtQuick
import QtTest
import net.asivery.AppLoad 1.0
import ".."
import "../qml"

// The whole frontend against recorded responses (fixtures/demo.json): what a user sees and does. TestCase itself is invisible, so the
// frontend goes on the visible stage around it.
Item {
    id: stage
    width: 810
    height: 1080

TestCase {
    id: testCase
    name: "App"
    when: windowShown

    FakeBackend { id: fake }
    Component { id: mainComponent; Main { width: 810; height: 1080 } }

    property var installedFixture: ({})

    function start(overrides) {
        fake.install()
        var base = { "ConnectionService.GetCurrentConnection": { deviceType: "rmppure", deviceId: "demo" } }
        for (var k in (overrides || {})) base[k] = overrides[k]
        fake.loadFixture(Qt.resolvedUrl("fixtures/demo.json"), base)
        installedFixture = fake.responses["PackagesService.GetInstalledPackagesWithVersions"]
        var root = createTemporaryObject(mainComponent, stage)
        fake.sayHello(0)
        tryVerify(function() { return fake.callsTo("PackagesService.GetPackages").length > 0 }, 3000)
        tryVerify(function() { return root.children.length > 0 && findChild(root, "mods-view") !== null })
        wait(50)
        return root
    }

    function app(root) { return findChild(root, "mods-view").app }
    function packages() { return fake.responses["PackagesService.GetPackages"] }
    // notInstalledFromFixture is notInstalled before start(), read straight from the fixture file.
    function notInstalledFromFixture() {
        var xhr = new XMLHttpRequest()
        xhr.open("GET", Qt.resolvedUrl("fixtures/demo.json"), false)
        xhr.send()
        var r = JSON.parse(xhr.responseText).responses
        var installed = r["PackagesService.GetInstalledPackagesWithVersions"]
        var list = r["PackagesService.GetPackages"]
        for (var i = 0; i < list.length; i++)
            if (installed[list[i].name] === undefined && !list[i].hidden) return list[i].name
        return ""
    }
    function notInstalled() {
        var list = packages()
        for (var i = 0; i < list.length; i++)
            if (installedFixture[list[i].name] === undefined && !list[i].hidden) return list[i].name
        return ""
    }
    // within finds a named item inside a named container, as rows of the same mod appear in several views.
    function within(root, container, name) {
        return findChild(findChild(root, container), name)
    }
    function searchFor(root, text) {
        findChild(root, "search-input").text = text
        wait(50)
    }
    function plainSim(name) {
        return { "PackagesService.SimulateInstall": { packages: [name], requested: [name] }, "Backend.ApplyPlan": "plan-1" }
    }
    function clickIn(root, container, name) {
        var item = within(root, container, name)
        verify(item !== null, "no item " + name + " in " + container)
        verify(item.visible, name + " is not visible")
        settle(item)
        mouseClick(item)
        return item
    }
    // Positioners (Row, Column, Flow) place their children on the next frame, so a button that just appeared is not where it will be.
    function settle(item) {
        if (item.parent) waitForItemPolished(item.parent)
        wait(30)
    }
    // scrollTo brings item into a Flickable's view, once its positioners have placed it.
    function scrollTo(flickable, item) {
        settle(item)
        waitForItemPolished(flickable.contentItem)
        wait(50)
        flickable.contentY = Math.max(0, Math.min(flickable.contentHeight - flickable.height, item.mapToItem(flickable.contentItem, 0, 0).y - flickable.height / 2))
        wait(100)
    }
    function click(root, name) {
        var item = findChild(root, name)
        verify(item !== null, "no item " + name)
        verify(item.visible, name + " is not visible")
        settle(item)
        mouseClick(item)
        return item
    }

    function test_loadsTheTabletAndTheCatalog() {
        var root = start()
        tryCompare(findChild(root, "device-name"), "text", "Paper Pure")
        tryVerify(function() { return app(root).packages.length === packages().length })
        compare(app(root).installedCount, Object.keys(installedFixture).length)
        click(root, "tab-installed")
        var installedList = findChild(root, "installed-list")
        tryVerify(function() { return installedList.items.length === Object.keys(installedFixture).length })
    }

    function test_stagingAnInstallShowsTheChangesBar() {
        var root = start(plainSim(notInstalledFromFixture()))
        var name = notInstalled()
        verify(name !== "")
        searchFor(root, name)
        tryVerify(function() { var a = within(root, "discover-list", "action-" + name); return a !== null && a.visible }, 3000)
        clickIn(root, "discover-list", "action-" + name)
        var bar = findChild(root, "changes-bar")
        tryVerify(function() { return bar.visible })
        compare(findChild(root, "changes-count").text, "1")
        tryVerify(function() { return fake.callsTo("PackagesService.SimulateInstall").length > 0 }, 3000)
        compare(fake.callsTo("PackagesService.SimulateInstall")[0].args[0], [name])
        tryVerify(function() { return findChild(root, "changes-detail").text.indexOf("install") >= 0 }, 3000)
        verify(within(root, "discover-list", "staged-" + name).visible, "the row shows the mod as added")
    }

    function test_stagingARemovalOfAnInstalledMod() {
        var root = start({ "PackagesService.SimulateUninstall": { packages: ["koreader"], installFirst: false } })
        findChild(root, "mods-view").viewMode = "list"    // rows: on this small stage koreader's card is below the edge
        click(root, "tab-installed")
        tryVerify(function() { var a = within(root, "installed-list", "action-koreader"); return a !== null && a.visible }, 3000)
        clickIn(root, "installed-list", "action-koreader")
        tryCompare(findChild(root, "changes-detail"), "text", "1 removal", 3000)
        // A removal is framed dashed, where an install or upgrade is framed solid.
        var row = within(root, "installed-list", "mod-koreader")
        verify(findChild(row, "removing-frame").visible, "dashed")
        verify(!findChild(row, "staged-frame").visible, "not solid")
        compare(app(root).plan.remove, ["koreader"])
    }

    // The recorded simulation pulls in xovi-extensions, which asks whether to add its companion; Apply waits for the answer.
    function test_aQuestionWaitsForAnAnswer() {
        var root = start()
        var name = notInstalled()
        app(root).toggleInstall(name)
        tryCompare(findChild(root, "changes-detail"), "text", "A question to answer", 3000)
        verify(!app(root).canApply)
        click(root, "changes-review")
        verify(findChild(root, "questions").visible)
        click(root, "gate-yes-xovi-extensions")
        tryVerify(function() { return app(root).plan.answers.companions.indexOf("tripletap") >= 0 })
        tryVerify(function() { return fake.callsTo("PackagesService.SimulateInstall").some(function(c) { return c.args[0].indexOf("tripletap") >= 0 }) }, 3000)
    }

    function test_aConflictBlocksApply() {
        var root = start({ "PackagesService.SimulateInstall": { error: "unable to select packages", conflicts: [{ queueEntry: "a", package: "a", blocks: "b" }] } })
        app(root).toggleInstall(notInstalled())
        tryCompare(findChild(root, "changes-detail"), "text", "Remove one of the conflicting mods to apply.", 3000)
        verify(!findChild(root, "changes-apply").enabled)
        click(root, "changes-review")
        verify(findChild(root, "conflict").visible)
        verify(!findChild(root, "review-apply").enabled)
    }

    function test_applyRunsThePlanInTheBackendAndShowsTheResult() {
        var root = start(plainSim(notInstalledFromFixture()))
        var name = notInstalled()
        app(root).toggleInstall(name)
        tryVerify(function() { return app(root).canApply }, 3000)
        click(root, "changes-apply")
        tryVerify(function() { return fake.callsTo("Backend.ApplyPlan").length === 1 })
        var request = fake.callsTo("Backend.ApplyPlan")[0].args[0]
        compare(request.install, [name])
        compare(request.device, "rmppure")
        tryVerify(function() { return findChild(root, "applying-view").visible })
        compare(findChild(root, "applying-title").text, "Applying changes")
        verify(!findChild(root, "changes-bar").visible, "the bar hides while applying")

        fake.emitEvent("plan:phase", { planId: "plan-1", phase: "install", operationId: "plan-1-install", names: [name] })
        fake.emitEvent("op:progress", { id: "plan-1-install", progress: { component: name, index: 0, total: 1, status: "installing", message: "Installing " + name } })
        tryCompare(findChild(findChild(root, "progress-" + name), "progress-state"), "text", "Working…")
        verify(findChild(root, "applying-output").text.indexOf("Installing " + name) >= 0)
        fake.emitEvent("op:progress", { id: "plan-1-install", progress: { component: name, index: 0, total: 1, status: "completed", message: "" } })
        fake.emitEvent("plan:done", { planId: "plan-1", outcome: "succeeded", done: ["install"], request: request, startedAt: "2026-11-30T10:00:00Z", finishedAt: "2026-11-30T10:01:00Z" })
        tryCompare(findChild(root, "applying-title"), "text", "Changes applied")
        compare(app(root).planCount, 0, "applied changes leave the list")
        click(root, "applying-done")
        tryVerify(function() { return fake.callsTo("Backend.ClearLastPlan").length === 1 })
        verify(!findChild(root, "applying-view").visible)
    }

    function test_aFailedPlanOffersRetry() {
        var overrides = plainSim(notInstalledFromFixture())
        overrides["Backend.ApplyPlan"] = "plan-2"
        var root = start(overrides)
        app(root).toggleInstall(notInstalled())
        tryVerify(function() { return app(root).canApply }, 3000)
        app(root).apply()
        tryVerify(function() { return app(root).applying })
        var request = fake.callsTo("Backend.ApplyPlan")[0].args[0]
        fake.emitEvent("plan:done", { planId: "plan-2", outcome: "failed", phase: "install", error: "network down", done: [], request: request })
        tryCompare(findChild(root, "applying-title"), "text", "Changes failed")
        verify(findChild(root, "applying-detail").text.indexOf("network down") >= 0)
        verify(findChild(root, "applying-retry").visible, "the changes stay staged for a retry")
    }

    // A frontend opened while the backend applies changes (after a xochitl restart) picks the plan up.
    function test_resumesARunningPlan() {
        var root = start({ "Backend.Status": { version: "test", frontends: 1, operations: [],
            plan: { id: "plan-9", phase: "install", request: { device: "rmppure", remove: [], upgrade: [], install: ["x"], planned: { remove: [], upgrade: [], install: ["x"] } }, done: [] } } })
        tryVerify(function() { return findChild(root, "applying-view").visible }, 3000)
        verify(findChild(root, "progress-x") !== null)
    }

    function test_closeWhenIdleStopsTheBackend() {
        var root = start()
        var closed = false
        root.close.connect(function() { closed = true })
        click(root, "close-button")
        verify(closed)
        root.unloading()
        compare(FakeAppLoad.terminateCount, 1)
    }

    function test_closeWhileApplyingKeepsTheBackend() {
        var overrides = plainSim(notInstalledFromFixture())
        overrides["Backend.ApplyPlan"] = "plan-3"
        var root = start(overrides)
        app(root).toggleInstall(notInstalled())
        tryVerify(function() { return app(root).canApply }, 3000)
        app(root).apply()
        tryVerify(function() { return app(root).applying })
        findChild(root, "applying-view").visible = false
        var closed = false
        root.close.connect(function() { closed = true })
        root.overlay = ""
        click(root, "close-button")
        verify(!closed, "asks first")
        verify(findChild(root, "close-dialog").visible)
        click(root, "close-keep-going")
        verify(closed)
        root.unloading()
        compare(FakeAppLoad.terminateCount, 0, "the backend keeps going")
    }

    function test_promptIsAnsweredWithTheChosenAction() {
        var root = start({ "OperationsService.RespondToOperation": null })
        fake.emitEvent("op:prompt", { id: "op-7", request: { title: "Hashtable rebuilt", message: "How should the interface start?", primaryAction: "start_with_mods",
            cancelText: "Not now", actions: [{ id: "start_with_mods", label: "Start with mods" }, { id: "start_stock", label: "Start without mods" }] } })
        tryVerify(function() { return findChild(root, "prompt-dialog").visible })
        compare(findChild(findChild(root, "prompt-dialog"), "dialog-title").text, "Hashtable rebuilt")
        click(root, "prompt-action-start_with_mods")
        tryVerify(function() { return fake.callsTo("OperationsService.RespondToOperation").length === 1 })
        compare(fake.callsTo("OperationsService.RespondToOperation")[0].args, ["op-7", "start_with_mods"])
        verify(!findChild(root, "prompt-dialog").visible)
    }

    // After the tablet has slept (the minute timer sees the wall clock jump), a catalog older than an hour is refreshed, quietly, once
    // Wi-Fi has had time to come back. Without a sleep, or with a fresh catalog, nothing happens.
    function test_refreshesAStaleCatalogAfterSleep() {
        var root = start({ "PackagesService.RefreshMetadata": null })
        var state = app(root)
        state.wakeDelay = 20
        var t0 = state.catalogLoadedAt
        verify(t0 > 0, "the catalog load is timed")

        state.lastTick = 0
        state.wakeCheck(t0 + 60 * 1000)                       // first tick
        state.wakeCheck(t0 + 2 * 60 * 1000)                   // awake, a minute later
        wait(100)
        compare(fake.callsTo("PackagesService.RefreshMetadata").length, 0, "no sleep, no refresh")

        state.wakeCheck(t0 + 30 * 60 * 1000)                  // slept 28 minutes, but the catalog is only 30 minutes old
        wait(100)
        compare(fake.callsTo("PackagesService.RefreshMetadata").length, 0, "a fresh catalog is kept")

        state.wakeCheck(t0 + 5 * 60 * 60 * 1000)              // slept hours
        tryVerify(function() { return fake.callsTo("PackagesService.RefreshMetadata").length === 1 }, 2000, "refreshed after the sleep")
        tryVerify(function() { return state.catalogLoadedAt > t0 }, 2000, "and the catalog reloaded")
    }

    function test_refreshAfterSleepIsQuietAndWaitsForAPlan() {
        var root = start({ "PackagesService.RefreshMetadata": { error: { message: "no network", kind: "RuntimeError" } } })
        var state = app(root)
        state.wakeDelay = 20
        var flashes = []
        state.flash.connect(function(m) { flashes.push(m) })
        state.applying = true
        state.lastTick = 0
        state.wakeCheck(state.catalogLoadedAt + 1000)
        state.wakeCheck(state.catalogLoadedAt + 5 * 60 * 60 * 1000)
        wait(150)
        compare(fake.callsTo("PackagesService.RefreshMetadata").length, 0, "no refresh while changes are applied")
        state.applying = false
        state.refreshCatalog(true)
        tryVerify(function() { return fake.callsTo("PackagesService.RefreshMetadata").length === 1 })
        wait(100)
        compare(flashes, [], "a refresh nobody asked for shows no message when it fails")
        state.refreshCatalog()
        tryCompare(flashes, "length", 1, 2000, "one asked for does")
    }

    // An operation the backend gave up on (op:stalled) says why, not just "canceled".
    function test_stalledOperationSaysWhy() {
        var root = start({ "PackagesService.RunSystemTask": null })
        app(root).runOperation("Turning off automatic updates", "PackagesService.RunSystemTask", ["disable-updates", "rmppure"])
        tryVerify(function() { return fake.callsTo("PackagesService.RunSystemTask").length === 1 })
        var id = fake.callsTo("PackagesService.RunSystemTask")[0].args[0]
        fake.emitEvent("op:stalled", { id: id, message: "Nothing happened for a long time, so veManager stopped waiting." })
        fake.emitEvent("op:done", { id: id, ok: false, canceled: true, error: "canceled" })
        var dialog = findChild(root, "operation-dialog")
        tryCompare(findChild(dialog, "dialog-title"), "text", "Failed")
        compare(findChild(dialog, "dialog-message").text, "Nothing happened for a long time, so veManager stopped waiting.")
    }

    // The lists scroll. A scroll never clears the whole screen (on the tablet it only asks for xochitl's background ghost removal); a
    // view change does, where nothing gentler is there: here, with no xochitl, by the black flash that stands in for it.
    function test_scrollingNeverClearsTheWholeScreen() {
        var root = start({})
        findChild(root, "mods-view").mode = "all"
        findChild(root, "mods-view").viewMode = "list"
        wait(100)
        var flick = findChild(findChild(root, "discover-list"), "mod-list-flickable")
        verify(flick.contentHeight > flick.height, "the catalog is longer than the screen")
        var flash = findChild(root, "eink-flash")
        tryVerify(function() { return !flash.visible }, 2000)
        var seen = false
        flash.visibleChanged.connect(function() { if (flash.visible) seen = true })
        // As on the tablet, where the framebuffer's ghost removal is there: a scroll must not ask for it either (it redraws the whole
        // screen on a Paper Pro, flashing everything above the list).
        var ghostRemovals = 0
        var eink = root.einkForTests
        eink.resolved = true
        eink.framebuffer = { scheduleGhostRemoval: function() { ghostRemovals++ } }
        mouseDrag(flick, flick.width / 2, flick.height * 0.8, 0, -flick.height * 0.5)
        tryVerify(function() { return flick.contentY > 0 && !flick.moving }, 3000, "it scrolled")
        wait(800)
        verify(!seen, "a scroll cleared the whole screen")
        compare(ghostRemovals, 0, "a scroll asked for ghost removal, which redraws the whole screen")
        eink.framebuffer = null
        root.section = "system"
        tryVerify(function() { return seen }, 2000, "a view change clears it")
        root.section = "mods"
        // A new list starts at the top.
        findChild(root, "mods-view").mode = "starred"
        wait(50)
        compare(flick.contentY, 0)
    }

    // A mod that conflicts with an installed one shows Conflicts in its row instead of an add button, and its details say why and keep
    // Add disabled; the details list models, dependencies, conflicts and categories as the desktop does.
    function test_conflictsAndTheDesktopsDetails() {
        var name = notInstalledFromFixture()
        var conflicts = {}
        conflicts[name] = { conflictsWith: "dock-buttons", queued: false }
        var root = start({ "PackagesService.GetPackageConflicts": conflicts, "PackagesService.GetReadmeContent": "", "PackagesService.GetPackageReleases": [] })
        tryVerify(function() { return fake.callsTo("PackagesService.GetPackageConflicts").length > 0 }, 3000, "conflicts are asked for")
        var call = fake.callsTo("PackagesService.GetPackageConflicts")[0]
        compare(call.args.length, 4, "installed, the install request, device, firmware")
        searchFor(root, name)
        tryVerify(function() { var c = within(root, "discover-list", "conflicts-" + name); return c !== null && c.visible }, 3000, "the row shows Conflicts")
        verify(!within(root, "discover-list", "action-" + name).visible, "no add button")

        root.detailName = name
        wait(300)
        var details = findChild(root, "details-view")
        verify(!findChild(details, "details-action").enabled, "Add is disabled")
        compare(findChild(details, "details-conflict-reason").text, "Conflicts with dock-buttons, which is installed")
        var pkg = app(root).packageNamed(name)
        if ((pkg.devices || []).length) verify(findChild(details, "details-models").text.indexOf("Models") >= 0)
        if ((pkg.categories || []).length) verify(findChild(details, "details-categories").visible)
        // A mod with conflicts lists them, and marks the installed ones.
        var withConflicts = packages().filter(function(p) { return (p.conflicts || []).length > 0 })[0]
        verify(withConflicts !== undefined, "a fixture mod with conflicts")
        root.detailName = withConflicts.name
        wait(300)
        verify(findChild(details, "details-conflicts").text.indexOf(withConflicts.conflicts[0]) >= 0)
        // Version constraints survive the styled text.
        var constrained = packages().filter(function(p) { return (p.depends || []).some(function(d) { return d.indexOf("<") >= 0 }) })[0]
        if (constrained) {
            root.detailName = constrained.name
            wait(300)
            var lt = constrained.depends.filter(function(d) { return d.indexOf("<") >= 0 })[0]
            verify(findChild(details, "details-dependencies").text.indexOf(lt.replace("<", "&lt;")) >= 0, "the constraint " + lt + " is shown")
        }
        verify(findChild(details, "project-qr").visible === !!withConflicts.url, "the project's QR button in the header")
    }

    // Discover as on the desktop: More's menu holds the other categories and stays highlighted while one is shown, with its name over
    // the list; Sort is a menu in groups; cards and rows swap.
    function test_discoverMenusHeadingAndViews() {
        var root = start({})
        var mods = findChild(root, "mods-view")
        wait(100)
        verify(findChild(root, "discover-overview").visible, "Overview first")
        var more = findChild(root, "chip-more")
        verify(more.visible, "more categories than chips")
        mouseClick(more)
        var menu = findChild(root, "more-menu")
        tryVerify(function() { return menu.open }, 1000, "More opens its menu")
        var hidden = mods.hiddenCats[0]
        mouseClick(findChild(menu, "menu-" + hidden.slug))
        verify(!menu.open)
        compare(mods.mode, "category"); compare(mods.category, hidden.slug)
        verify(more.chosen, "More is highlighted while one of its categories is shown")
        compare(findChild(root, "discover-title").text, hidden.label.toUpperCase())

        mouseClick(findChild(root, "sort-button"))
        var sortMenu = findChild(root, "sort-menu")
        tryVerify(function() { return sortMenu.open }, 1000)
        compare(sortMenu.groups.length, 3, "Popular and Downloads, Newest and Updated, A–Z")
        mouseClick(findChild(sortMenu, "menu-name"))
        compare(mods.sort, "name")
        compare(findChild(root, "sort-button").text, "A–Z")

        compare(mods.viewMode, "grid", "cards first, as on the desktop")
        verify(findChild(root, "discover-list").columns !== undefined, "a card grid")
        mouseClick(findChild(root, "view-toggle"))
        compare(mods.viewMode, "list")
        verify(findChild(root, "discover-list").visibleRows !== undefined, "rows")
    }

    // The Overview's rows lead to the full lists, and a developer to their mods, with Back to where it came from and Follow there.
    function test_overviewSeeAllDevelopersAndFollow() {
        var root = start({ "PackagesService.ToggleFollow": true, "PackagesService.GetFollows": [] })
        var mods = findChild(root, "mods-view")
        wait(100)
        verify(findChild(root, "section-popular").visible)
        verify(findChild(root, "section-recent").visible)
        verify(findChild(root, "section-developers").visible)
        // Scrolled to, as the Overview is longer than this small stage.
        function tapInOverview(name) {
            var item = findChild(root, name), ov = findChild(root, "discover-overview")
            ov.contentY = Math.max(0, Math.min(ov.contentHeight - ov.height, item.mapToItem(ov.contentItem, 0, 0).y - 60))
            wait(100)
            mouseClick(item, 2, 2)
        }
        tapInOverview("see-all-recent")
        compare(mods.mode, "all"); compare(mods.sort, "added")
        verify(findChild(root, "discover-back").visible)
        mouseClick(findChild(root, "discover-back"))
        compare(mods.mode, "overview")

        tapInOverview("see-all-developers")
        compare(mods.devView, "all")
        var dev = mods.developers[0].name
        tryVerify(function() { return findChild(root, "developer-" + dev) !== null }, 2000)
        mouseClick(findChild(root, "developer-" + dev), 10, 10)
        compare(mods.devView, dev)
        compare(findChild(root, "discover-title").text, ("Mods by " + dev).toUpperCase())
        verify(mods.items.every(function(p) { return p.upstreamAuthor === dev }))
        wait(150)    // the heading's row of buttons lays out a frame later
        mouseClick(findChild(root, "follow-developer"))
        tryVerify(function() { return fake.callsTo("PackagesService.ToggleFollow").length === 1 }, 2000)
        compare(fake.callsTo("PackagesService.ToggleFollow")[0].args, [dev])
        tryCompare(findChild(root, "follow-developer"), "text", "Following")
        mouseClick(findChild(root, "discover-back"))
        compare(mods.devView, "all", "back to All developers")
    }

    // Following a developer: their mods first released since show in "From developers you follow", Discover counts them, and the
    // Developers row steps aside. (The feed's shared code used Array.flatMap, which the tablet's Qt lacks: it never showed there.)
    function test_followFeed() {
        var xhr = new XMLHttpRequest()
        xhr.open("GET", Qt.resolvedUrl("fixtures/demo.json"), false); xhr.send()
        var r = JSON.parse(xhr.responseText).responses
        var installed = r["PackagesService.GetInstalledPackagesWithVersions"]
        var fresh = r["PackagesService.GetPackages"].filter(function(p) { return p.compatible && !p.hidden && p.firstReleased && installed[p.name] === undefined })
            .sort(function(a, b) { return b.firstReleased.localeCompare(a.firstReleased) })
        var dev = fresh[0].upstreamAuthor
        var followedAt = new Date(Date.parse(fresh[0].firstReleased) - 86400000).toISOString()
        var root = start({ "PackagesService.GetFollows": [{ name: dev, followedAt: followedAt, seen: [] }] })
        var mods = findChild(root, "mods-view")
        tryVerify(function() { return mods.feed.length > 0 }, 3000, "the feed fills")
        verify(mods.feed.every(function(p) { return p.upstreamAuthor === dev && p.firstReleased > followedAt }))
        verify(findChild(root, "section-feed").visible)
        verify(!findChild(root, "section-developers").visible, "the Developers row steps aside")
        compare(findChild(root, "tab-discover") !== null, true)
    }

    // A mod that does not suit the tablet says why instead of offering to add it, in its card and its details; Installed and Upgrades
    // have the cards/rows toggle too.
    function test_incompatibleAndTheOtherTabsViews() {
        var name = notInstalledFromFixture()
        var overrides = {}
        var xhr = new XMLHttpRequest()
        xhr.open("GET", Qt.resolvedUrl("fixtures/demo.json"), false); xhr.send()
        var list = JSON.parse(xhr.responseText).responses["PackagesService.GetPackages"].map(function(p) {
            return p.name === name ? Object.assign({}, p, { compatible: false, incompatibleReason: "device" }) : p
        })
        var root = start({ "PackagesService.GetPackages": list, "PackagesService.GetReadmeContent": "", "PackagesService.GetPackageReleases": [] })
        searchFor(root, name)
        // Last, behind "› 1 incompatible", as on the desktop; then dimmed with its reason.
        tryVerify(function() { return within(root, "discover-list", "incompatible-toggle") !== null }, 3000, "the incompatible mods are grouped")
        compare(within(root, "discover-list", "incompatible-" + name), null, "hidden until the toggle is opened")
        clickIn(root, "discover-list", "incompatible-toggle")
        tryVerify(function() { var b = within(root, "discover-list", "incompatible-" + name); return b !== null && b.visible }, 3000, "the card says it is incompatible")
        compare(app(root).incompatibleLabel(name), "Other models")
        root.detailName = name
        wait(300)
        var details = findChild(root, "details-view")
        verify(!findChild(details, "details-action").enabled, "Add is disabled")
        verify(findChild(details, "details-compatibility").text.indexOf("Other models") >= 0)
        root.detailName = ""
        searchFor(root, "")

        click(root, "tab-installed")
        verify(findChild(root, "installed-view-toggle").visible)
        var mods = findChild(root, "mods-view")
        compare(mods.viewMode, "grid")
        verify(findChild(root, "installed-list").columns !== undefined, "Installed as cards")
        click(root, "installed-view-toggle")
        compare(mods.viewMode, "list")
        verify(findChild(root, "installed-list").visibleRows !== undefined, "Installed as rows")
        click(root, "tab-upgrades")
        verify(findChild(root, "upgrades-view-toggle").visible)
        click(root, "upgrades-view-toggle")
        compare(mods.viewMode, "grid", "the same choice everywhere")
        verify(findChild(root, "upgrades-grid").visible)
    }

    // An installed mod the catalog does not list (sideloaded, as this app) is described from what Vellum has installed.
    function test_detailsOfAModNotInTheCatalog() {
        var installed = { "vemanager": "0.1.0-r11" }
        var root = start({
            "PackagesService.GetInstalledPackagesWithVersions": installed,
            "Backend.LocalPackageInfo": { name: "vemanager", version: "0.1.0-r11", description: "Browse, install, remove and upgrade mods on the tablet itself, without a computer",
                webpage: "https://github.com/bjornwiberg/veManager", license: "GPL-3.0", size: "16 MiB", depends: ["appload"] },
            "PackagesService.GetPackageReleases": []
        })
        tryVerify(function() { return app(root).installed["vemanager"] !== undefined }, 3000)
        root.detailName = "vemanager"
        var details = findChild(root, "details-view")
        tryVerify(function() { return fake.callsTo("Backend.LocalPackageInfo").length === 1 }, 2000)
        tryVerify(function() { return details.localInfo !== null }, 2000)
        verify(findChild(details, "details-not-in-catalog").visible)
        compare(findChild(details, "fact-Installed size").text, "16 MiB")
        compare(findChild(details, "fact-Downloads"), null, "unknown facts are left out")
        compare(findChild(details, "fact-License").text, "GPL-3.0")
        // Its own README comes with the app.
        tryCompare(details, "readmeState", "", 3000)
        verify(details.readme.length > 3, "the README shows")
        compare(findChild(details, "fact-Version").text, "0.1.0-r11")
        compare(findChild(details, "project-url").text, "github.com/bjornwiberg/veManager")
        verify(findChild(details, "details-dependencies").text.indexOf("appload") >= 0)
    }

    // Opening the incompatible group at the end of a long list keeps the scroll position.
    function test_openingTheIncompatibleGroupKeepsTheScroll() {
        var xhr = new XMLHttpRequest()
        xhr.open("GET", Qt.resolvedUrl("fixtures/demo.json"), false); xhr.send()
        var list = JSON.parse(xhr.responseText).responses["PackagesService.GetPackages"]
        var root = start({ "PackagesService.GetPackages": list })
        var mods = findChild(root, "mods-view")
        mods.viewMode = "list"
        mods.mode = "all"
        wait(200)
        var paged = findChild(root, "discover-list"), flick = findChild(paged, "mod-list-flickable")
        verify(paged.incompatible.length > 0, "the demo catalog has incompatible mods")
        flick.positionViewAtEnd()
        wait(200)
        var y = flick.contentY
        verify(y > 0, "scrolled down")
        paged.toggleIncompatible()
        wait(200)
        verify(paged.showIncompatible)
        compare(Math.round(flick.contentY), Math.round(y), "the scroll position is kept")
    }

    // An installed mod shows Installed in Discover, as on the desktop; it is removed from the Installed tab.
    function test_installedShowsInstalledInDiscover() {
        var root = start({})
        var name = Object.keys(installedFixture).filter(function(n) { return app(root).packageNamed(n) && !app(root).packageNamed(n).hidden })[0]
        searchFor(root, name)
        tryVerify(function() { var b = within(root, "discover-list", "installed-" + name); return b !== null && b.visible }, 3000)
    }

    // A staged install shows ✕ ("Don't install") and a framed card, as the desktop's green one; the bar says Show; the review lists it
    // framed with ✕, and Clear all is off once nothing is staged.
    function test_stagedChangesLookAndClear() {
        var name = notInstalledFromFixture()
        var root = start(plainSim(name))
        searchFor(root, name)
        clickIn(root, "discover-list", "action-" + name)
        tryVerify(function() { var x = within(root, "discover-list", "staged-" + name); return x !== null && x.visible }, 3000)
        compare(within(root, "discover-list", "staged-" + name).name, "Don't install " + name)
        verify(findChild(within(root, "discover-list", "mod-" + name), "staged-frame").visible, "the card is framed")
        compare(findChild(root, "changes-review").text, "Show")
        click(root, "changes-review")
        verify(findChild(root, "requested-" + name).visible)
        verify(findChild(root, "clear-all").enabled)
        click(root, "take-out-" + name)
        tryVerify(function() { return app(root).planCount === 0 }, 2000)
        verify(!findChild(root, "clear-all").enabled, "Clear all is off with nothing staged")
        verify(!findChild(root, "review-apply").enabled)
    }

    // veManager does not remove itself: no remove action on its card or in its details (removal is over SSH), and changes that would
    // take it out with something it needs cannot be applied.
    function test_veManagerDoesNotRemoveItself() {
        var installed = { "vemanager": "1.0.0-r0", "appload": "0.6.0-r2", "xovi": "0.2.4" }
        var root = start({
            "PackagesService.GetInstalledPackagesWithVersions": installed,
            "Backend.LocalPackageInfo": { name: "vemanager", version: "1.0.0-r0", description: "", webpage: "", license: "GPL-3.0", size: "16 MiB", depends: ["appload"] },
            "PackagesService.SimulateUninstall": { packages: ["appload", "vemanager"] },
            "PackagesService.GetPackageReleases": []
        })
        var state = app(root)
        tryVerify(function() { return state.installed["vemanager"] !== undefined }, 3000)
        compare(state.actionFor("vemanager"), "self")
        findChild(root, "mods-view").viewMode = "list"
        click(root, "tab-installed")
        tryVerify(function() { var b = within(root, "installed-list", "self-vemanager"); return b !== null && b.visible }, 3000, "its card says This app")
        compare(within(root, "installed-list", "action-vemanager").visible, false, "no trash icon")
        root.detailName = "vemanager"
        wait(300)
        var details = findChild(root, "details-view")
        verify(!findChild(details, "details-action").visible, "no Remove in its details")
        verify(findChild(details, "details-self").text.indexOf("vellum del vemanager") >= 0)
        root.detailName = ""
        // Removing appload would take veManager with it: not applied.
        state.toggleRemoval("appload")
        tryVerify(function() { return state.resolution.impliedRemovals.indexOf("vemanager") >= 0 }, 3000)
        verify(state.removesSelf)
        verify(!state.canApply, "Apply is off")
        verify(state.planDetail.indexOf("remove veManager itself") >= 0)
    }

    // A frontend that asks before the backend's own connect has finished gets no device; it asks again once the backend is connected.
    function test_asksForTheDeviceAgainOnceTheBackendIsConnected() {
        fake.install()
        fake.loadFixture(Qt.resolvedUrl("fixtures/demo.json"), { "ConnectionService.GetCurrentConnection": { deviceType: "", deviceId: "" } })
        var root = createTemporaryObject(mainComponent, stage)
        fake.sayHello(0)
        wait(300)
        compare(fake.callsTo("PackagesService.GetPackages").length, 0, "no device yet, no catalog")
        fake.responses["ConnectionService.GetCurrentConnection"] = { deviceType: "rmppure", deviceId: "demo" }
        fake.emitEvent("vellum:ready", null)
        tryVerify(function() { return fake.callsTo("PackagesService.GetPackages").length > 0 }, 3000, "the catalog loads once connected")
        tryVerify(function() { return app(root).packages.length > 0 }, 3000)
    }

    function test_typingEndsSoTheKeyboardGoesAway() {
        var root = start({})
        var input = findChild(root, "search-input")
        function type(text) { input.forceActiveFocus(); input.text = text; verify(input.activeFocus, "typing") }

        type("jq")
        input.accepted()
        verify(!input.activeFocus, "Enter ends typing")

        type("jq")
        mouseClick(findChild(root, "search-input").parent.children[2])
        verify(!input.activeFocus, "Clear ends typing")
        compare(input.text, "")

        type("jq")
        root.section = "system"
        wait(150)
        verify(!input.activeFocus, "another view ends typing")
        root.section = "mods"

        type("x")
        mouseClick(root, root.width / 2, root.height * 0.75)
        verify(!input.activeFocus, "a tap elsewhere ends typing")
    }

    // System's status, as the desktop's: whether the installed mods have builds for the newest OS, and the hashtable, with Rebuild.
    function test_systemOSReviewAndHashtable() {
        var root = start({
            "OSService.GetAvailableOSVersions": [{ version: "3.29.1.0", isLatest: true }, { version: "3.26.0.68", isInstalled: true }],
            "PackagesService.CheckOSCompatibility": { compatible: ["appload", "xovi"], incompatible: ["koreader"], noConstraint: [] },
            "DeviceService.CheckHashtabVersion": { installed: true, needsRebuild: true, hashtabVersion: "3.25.0.142", firmwareVersion: "3.26.0.68" },
            "PackagesService.RunMaintenanceCommand": null
        })
        var state = app(root)
        tryVerify(function() { return state.osUpdateAvailable }, 3000, "3.29.1.0 is newer than 3.26.0.68")
        tryVerify(function() { return fake.callsTo("PackagesService.CheckOSCompatibility").length === 1 }, 3000)
        compare(fake.callsTo("PackagesService.CheckOSCompatibility")[0].args, ["3.29.1.0"])
        click(root, "segment-system")
        var system = findChild(root, "system-view")
        tryVerify(function() { return system.compatText().indexOf("1 mod won't work on OS 3.29.1.0") >= 0 }, 3000)
        compare(findChild(root, "review-os").text, "Review")
        click(root, "review-os")
        verify(findChild(root, "os-review").visible)
        verify(system.willNotWork.indexOf("koreader") >= 0)
        verify(system.hashtabText().indexOf("Needs rebuilding") >= 0)
        var sc = system.scroller, rebuild = findChild(root, "rebuild-hashtable")
        sc.contentY = Math.max(0, Math.min(sc.contentHeight - sc.height, rebuild.mapToItem(sc.contentItem, 0, 0).y - 40))
        wait(100)
        click(root, "rebuild-hashtable")
        tryVerify(function() { return fake.callsTo("PackagesService.RunMaintenanceCommand").length === 1 }, 2000)
        compare(fake.callsTo("PackagesService.RunMaintenanceCommand")[0].args.slice(1), ["qt-resource-rebuilder", "rebuild_hashtable", "rmppure"])
    }

    // Safety (docs/port/M7-snapshots.md): snapshots listed in System, a restore asks with what it changes, automatic rollback can be turned
    // off, and a rollback after changes is what the result banner says.
    function test_safetySnapshotsRestoreAndRollback() {
        var root = start({
            "Backend.Snapshots": [
                { id: "s2", created: "2026-12-02T10:15:00Z", reason: "known-good", mods: 31, knownGood: true },
                { id: "s1", created: "2026-12-02T10:10:00Z", reason: "pre-apply", mods: 30, knownGood: false }],
            "Backend.SnapshotDiff": { install: [{ name: "bettertoc", from: "1.5.3-r1", to: "1.5.1-r1" }], remove: ["broken"] },
            "Backend.RestoreSnapshot": "snapshot-1",
            "Backend.SetAutoRollback": null
        })
        var state = app(root)
        click(root, "segment-system")
        tryVerify(function() { return state.snapshots.length === 2 }, 3000)
        var system = findChild(root, "system-view")
        var sc = system.scroller, restore = findChild(root, "restore-snapshot-1")
        tryVerify(function() { return restore !== null })
        scrollTo(sc, restore)
        click(root, "restore-snapshot-1")
        var dialog = findChild(root, "restore-dialog")
        tryVerify(function() { return dialog.visible && dialog.message.indexOf("bettertoc 1.5.3-r1 → 1.5.1-r1") >= 0 && dialog.message.indexOf("remove broken") >= 0 }, 2000)
        compare(fake.callsTo("Backend.SnapshotDiff")[0].args, ["s1"])
        click(root, "restore-confirm")
        tryVerify(function() { return fake.callsTo("Backend.RestoreSnapshot").length === 1 })
        compare(fake.callsTo("Backend.RestoreSnapshot")[0].args, ["s1"])
        verify(!dialog.visible)
        tryVerify(function() { return !!state.snapshotJob && state.snapshotJob.id === "snapshot-1" })

        fake.emitEvent("snapshot:progress", { job: "snapshot-1", step: "Removing 1 mod the snapshot did not have" })
        tryVerify(function() { return state.snapshotJob && state.snapshotJob.step.indexOf("Removing") === 0 })
        verify(!findChild(root, "take-snapshot").enabled, "nothing else starts while a snapshot is restored")
        verify(findChild(root, "restore-progress").visible, "a restore shows its progress")
        fake.emitEvent("snapshot:done", { job: "snapshot-1", kind: "restore", ok: true, notes: [] })
        tryVerify(function() { return state.snapshotJob.done && findChild(root, "take-snapshot").enabled })
        compare(findChild(findChild(root, "restore-progress"), "dialog-title").text, "Snapshot restored")
        click(root, "restore-progress-close")
        tryVerify(function() { return fake.callsTo("Backend.ClearLastSnapshotJob").length === 1 })
        verify(!findChild(root, "restore-progress").visible)

        scrollTo(sc, findChild(root, "auto-rollback"))
        click(root, "auto-rollback")
        tryVerify(function() { return fake.callsTo("Backend.SetAutoRollback").length === 1 })
        compare(fake.callsTo("Backend.SetAutoRollback")[0].args, [false])

        click(root, "segment-mods")
        fake.emitEvent("plan:safety", { planId: "plan-9", outcome: "succeeded", done: ["install"], request: {},
            safety: { health: "rolled-back", snapshot: "s1", message: "The interface crashed 2 times after the changes. veManager put back your mods as they were before (snapshot of 11:10)." } })
        tryCompare(findChild(root, "result-banner"), "visible", true)
        verify(findChild(root, "result-detail").text.indexOf("crashed 2 times") >= 0)
        compare(state.safetyTitle(state.applyResult), "Changes undone")
    }

    function test_snapshotStorageIsSizedAutomatically() {
        var root = start({ "Backend.SafetySettings": { autoRollback: true, usedMB: 9, limitMB: 537, neededMB: 179, mods: 34, freeMB: 45000 } })
        var state = app(root)
        click(root, "segment-system")
        tryVerify(function() { return state.storageText() !== "" }, 3000)
        compare(state.storageText(), "Using 9 MB of up to 537 MB, sized automatically for your 34 mods (179 MB installed)")
        compare(state.storageNote(), "")
        state.safetyStatus = { autoRollback: true, usedMB: 290, limitMB: 300, neededMB: 410, mods: 40, freeMB: 3000 }
        verify(state.storageNote().indexOf("Not enough free space") >= 0)
    }

    function test_deletingASnapshotAsksFirst() {
        var snaps = [
            { id: "s2", created: "2026-12-02T10:15:00Z", reason: "known-good", mods: 31, knownGood: true },
            { id: "s1", created: "2026-12-02T10:10:00Z", reason: "pre-apply", mods: 30, knownGood: false }]
        var root = start({ "Backend.Snapshots": function() { return snaps }, "Backend.DeleteSnapshot": function(args) { snaps = snaps.filter(function(s) { return s.id !== args[0] }); return null } })
        var state = app(root)
        click(root, "segment-system")
        tryVerify(function() { return state.snapshots.length === 2 }, 3000)
        var sc = findChild(root, "system-view").scroller
        scrollTo(sc, findChild(root, "delete-snapshot-0"))
        click(root, "delete-snapshot-0")
        var dialog = findChild(root, "delete-dialog")
        verify(dialog.visible)
        verify(dialog.message.indexOf("known good") >= 0, "deleting the known good snapshot says so")
        click(root, "delete-confirm")
        tryVerify(function() { return fake.callsTo("Backend.DeleteSnapshot").length === 1 })
        compare(fake.callsTo("Backend.DeleteSnapshot")[0].args, ["s2"])
        tryVerify(function() { return state.snapshots.length === 1 && state.snapshots[0].id === "s1" })
    }

    // A restore restarts the interface and closes veManager; its result is there when it opens again.
    function test_restoreResultAfterTheRestart() {
        var root = start({ "Backend.LastSnapshotJob": { job: "snapshot-9", kind: "restore", ok: true, id: "s1", notes: ["koreader was installed at its newest version, not 2026.07.1-r2"] } })
        var state = app(root)
        tryVerify(function() { return !!state.snapshotJob && state.snapshotJob.done }, 3000)
        click(root, "segment-system")
        tryVerify(function() { return findChild(root, "restore-progress").visible })
        verify(findChild(findChild(root, "restore-progress"), "dialog-message").text.indexOf("koreader was installed at its newest version") >= 0)
        // Over everything: shown on the Mods section too, not only in System.
        click(root, "segment-mods")
        verify(findChild(root, "restore-progress").visible)
    }

    // Done on the Applying view, while the interface is checked, closes it and leaves the banner saying so.
    function test_doneLeavesTheCheckingBanner() {
        var root = start({})
        var state = app(root)
        state.applyResult = { planId: "p", outcome: "succeeded", done: ["remove"], request: {}, safety: { health: "checking", snapshot: "s1" } }
        root.overlay = "applying"
        click(root, "applying-done")
        tryCompare(root, "overlay", "")
        tryCompare(findChild(root, "result-banner"), "visible", true)
        compare(state.safetyTitle(state.applyResult), "Checking the interface after the changes")
        state.applyResult = Object.assign({}, state.applyResult, { finishedAt: new Date(Date.now() - 60000).toISOString() })
        state.now = Date.now()
        compare(findChild(root, "result-detail").text, "About 2 minutes left. Apply waits until then.")
    }

    // ✕ hides the banner while the interface is checked; the check's end brings it back only when the changes were undone.
    function test_dismissingTheCheckingBanner() {
        var root = start({})
        var state = app(root)
        var checking = { planId: "p", outcome: "succeeded", done: ["install"], request: {}, safety: { health: "checking", snapshot: "s1" } }
        state.applyResult = checking
        tryCompare(findChild(root, "result-banner"), "visible", true)
        click(root, "dismiss-result")
        tryCompare(findChild(root, "result-banner"), "visible", false)
        compare(fake.callsTo("Backend.ClearLastPlan").length, 0, "the result stays in the backend until the check ends")
        fake.emitEvent("plan:safety", Object.assign({}, checking, { safety: { health: "healthy", snapshot: "s1" } }))
        wait(100)
        verify(!findChild(root, "result-banner").visible, "a healthy end stays dismissed")
        state.applyResult = checking
        click(root, "dismiss-result")
        fake.emitEvent("plan:safety", Object.assign({}, checking, { safety: { health: "rolled-back", snapshot: "s1", message: "The interface crashed 2 times after the changes." } }))
        tryCompare(findChild(root, "result-banner"), "visible", true)
    }

    // While the interface is checked, the Safety controls are locked and say why and for how long; the rollback setting too, as the
    // running check keeps the setting it started with.
    function test_safetyIsLockedDuringTheCheckAndSaysWhy() {
        var root = start({ "Backend.Snapshots": [{ id: "s1", created: "2026-12-02T10:10:00Z", reason: "pre-apply", mods: 30 }] })
        var state = app(root)
        click(root, "segment-system")
        tryVerify(function() { return state.snapshots.length === 1 }, 3000)
        verify(findChild(root, "auto-rollback").enabled)
        verify(!findChild(root, "auto-rollback-note").visible)
        state.applyResult = { planId: "p", outcome: "succeeded", done: ["install"], request: {}, finishedAt: new Date(Date.now() - 60000).toISOString(), safety: { health: "checking", snapshot: "s1" } }
        state.now = Date.now()
        verify(!findChild(root, "auto-rollback").enabled, "the rollback setting waits for the check")
        verify(!findChild(root, "take-snapshot").enabled)
        verify(!findChild(root, "restore-snapshot-0").enabled)
        var note = findChild(root, "auto-rollback-note")
        verify(note.visible)
        verify(note.text.indexOf("Locked while veManager checks the interface") === 0, note.text)
        verify(note.text.indexOf("About 2 minutes left.") > 0, note.text)
        verify(findChild(root, "take-snapshot-note").text.indexOf("Locked until the check is done") === 0)
        state.applyResult = Object.assign({}, state.applyResult, { safety: { health: "healthy", snapshot: "s1" } })
        verify(findChild(root, "auto-rollback").enabled)
        verify(findChild(root, "restore-snapshot-0").enabled)
        verify(!findChild(root, "auto-rollback-note").visible)
    }

    // With launcherctl and a launcher that replaces xochitl (oxide), automatic rollback cannot watch the interface: System says so.
    function test_automaticRollbackWithAnotherLauncher() {
        var root = start({ "Backend.SafetySettings": { autoRollback: true, usedMB: 9, limitMB: 537, neededMB: 179, mods: 34, freeMB: 45000, launcher: "fret", watchable: false } })
        var state = app(root)
        click(root, "segment-system")
        tryVerify(function() { return !!state.safetyStatus && state.safetyStatus.launcher === "fret" }, 3000)
        var row = findChild(root, "auto-rollback-detail")
        verify(row.text.indexOf("Not available with the fret launcher") === 0, row.text)
        verify(!findChild(root, "auto-rollback").visible, "nothing to turn on or off")
    }

    // A snapshot that matches the installed mods says so, and has nothing to restore.
    function test_aSnapshotOfTheCurrentModsSaysSo() {
        var root = start({ "Backend.Snapshots": [
            { id: "s2", created: "2026-12-02T22:49:00Z", reason: "known-good", mods: 34, knownGood: true, current: true },
            { id: "s1", created: "2026-12-02T19:11:00Z", reason: "known-good", mods: 35 }] })
        var state = app(root)
        click(root, "segment-system")
        tryVerify(function() { return state.snapshots.length === 2 }, 3000)
        verify(!findChild(root, "restore-snapshot-0").enabled, "restoring the current mods changes nothing")
        verify(findChild(root, "restore-snapshot-1").enabled)
    }

    function test_systemShowsVeManagersVersion() {
        var root = start({ "SystemService.GetAppVersion": "1.2.0" })
        click(root, "segment-system")
        tryCompare(findChild(findChild(root, "fact-veManager"), "fact-value"), "text", "1.2.0")
    }

    function test_systemViewTurnsOffAutomaticUpdates() {
        var root = start({ "DeviceService.GetUpdateServiceStatus": { enabled: true, running: true }, "PackagesService.RunSystemTask": null })
        click(root, "segment-system")
        tryVerify(function() { return findChild(root, "attention-updates").visible })
        verify(findChild(root, "attention-updates-text").text.indexOf("vellum reenable") >= 0, "the way back after an OS update is told before it")
        click(root, "disable-updates")
        tryVerify(function() { return fake.callsTo("PackagesService.RunSystemTask").length === 1 })
        var args = fake.callsTo("PackagesService.RunSystemTask")[0].args
        compare(args[1], "disable-updates")
        compare(args[2], "rmppure")
        verify(findChild(root, "operation-dialog").visible)
        fake.emitEvent("op:done", { id: args[0], ok: true })
        tryCompare(findChild(findChild(root, "operation-dialog"), "dialog-title"), "text", "Done")
    }

    function test_modDetailsAndQr() {
        var root = start({ "PackagesService.GetReadmeContent": "# Title\n\nSee [the docs](https://example.com/docs).", "PackagesService.GetPackageReleases": [] })
        var list = packages(), name = ""
        for (var i = 0; i < list.length && !name; i++) if (list[i].readmeUrl) name = list[i].name
        verify(name !== "", "a fixture mod with a README")
        root.detailName = name
        var details = findChild(root, "details-view")
        tryVerify(function() { return details.visible })
        compare(findChild(details, "details-name").text, name)
        tryVerify(function() { return details.readme.length === 2 })
        if (findChild(details, "project-qr").visible) {
            click(root, "project-qr")
            verify(findChild(root, "qr-dialog").visible)
            compare(findChild(root, "qr-code").error, "")
            click(root, "qr-close")
        }
        click(root, "details-back")
        verify(!details.visible)
    }

    function test_upgradeAllStagesEveryCandidate() {
        var root = start()
        click(root, "tab-upgrades")
        tryVerify(function() { return findChild(root, "upgrade-all").visible })
        click(root, "upgrade-all")
        compare(app(root).plan.upgrade.sort(), Object.keys(fake.responses["PackagesService.GetUpgradeCandidates"]).sort())
    }

    function test_starsAreSavedThroughTheBackend() {
        var root = start({ "PackagesService.ToggleFavorite": true })
        var name = notInstalled()
        searchFor(root, name)
        tryVerify(function() { var a = within(root, "discover-list", "star-" + name); return a !== null && a.visible }, 3000)
        clickIn(root, "discover-list", "star-" + name)
        tryVerify(function() { return app(root).isFavorite(name) })
        compare(fake.callsTo("PackagesService.ToggleFavorite")[0].args, [name])
    }
}
}
