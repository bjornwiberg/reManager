import QtQuick
import QtTest
import net.asivery.AppLoad 1.0
import "../../tests"
import "../../qml"

// Renders the main screens against the recorded responses to PNG, for comparing with the mockups (scripts/remarkable/screenshots.sh).
// Not part of the test suite.
Item {
    id: stage
    width: 1620; height: 2160
    TestCase {
        name: "Screens"; when: windowShown
        FakeBackend { id: fake }
        Component { id: mainComponent; Main { width: 1620; height: 2160 } }

        // The recorded responses come from a Paper Pure; each render shows the model it is for.
        function deviceInfo(device) {
            var names = { rmpp: "Paper Pro", rmppmove: "Paper Pro Move", rm2: "reMarkable 2" }
            return { batteryLevel: "84", firmware: "3.26.0.68", free: "5.2G", machine: names[device],
                     model: device === "rm2" ? "reMarkable 2" : "reMarkable " + names[device], serial: "RM-DEMO-0000", total: "8.0G" }
        }

        function shot(root, file) {
            wait(450)    // past the test-only black flash a view change makes (Eink, with no xochitl GhostBuster here)
            var done = false
            root.grabToImage(function(r) { r.saveToFile("/out/" + file); done = true })
            tryVerify(function() { return done }, 5000)
        }

        // Other screens: the Paper Pro Move (narrower; Main.qml floors the scale) and landscape.
        function test_other_data() {
            return [
                { tag: "move", width: 954, height: 1696, device: "rmppmove" },
                { tag: "landscape-rmpp", width: 2160, height: 1620, device: "rmpp" },
                { tag: "landscape-rm2", width: 1872, height: 1404, device: "rm2" },
                { tag: "landscape-move", width: 1696, height: 954, device: "rmppmove" }
            ]
        }

        // Snapshots for System's Safety section: the known good set and the ones before recent changes.
        function demoSnapshots() {
            return [
                { id: "a", created: "2026-12-02T10:15:00Z", reason: "known-good", mods: 31, knownGood: true },
                { id: "b", created: "2026-12-02T10:12:00Z", reason: "pre-apply", mods: 30 },
                { id: "c", created: "2026-11-28T18:40:00Z", reason: "manual", mods: 29 }
            ]
        }

        function test_other(data) {
            fake.install()
            fake.loadFixture(Qt.resolvedUrl("../../tests/fixtures/demo.json"), {
                "Backend.Snapshots": demoSnapshots(),
                "Backend.SafetySettings": { autoRollback: true, usedMB: 9, limitMB: 537, neededMB: 179, mods: 34, freeMB: 45000 },
                "ConnectionService.GetCurrentConnection": { deviceType: data.device, deviceId: "demo" },
                "DeviceService.GetDeviceInfo": deviceInfo(data.device),
                "DeviceService.GetUpdateServiceStatus": { enabled: true, running: true },
                "PackagesService.SimulateInstall": { packages: ["bettertoc-collapse"], requested: ["bettertoc-collapse"] }
            })
            var root = createTemporaryObject(mainComponent, stage, { width: data.width, height: data.height })
            fake.sayHello(0)
            var app = findChild(root, "mods-view").app
            tryVerify(function() { return app.packages.length > 0 }, 3000)
            shot(root, data.tag + "-0-overview.png")
            findChild(root, "mods-view").mode = "all"
            app.toggleInstall("bettertoc-collapse")
            wait(700)
            shot(root, data.tag + "-1-all.png")
            root.section = "system"
            shot(root, data.tag + "-2-system.png")
            root.section = "mods"
            root.detailName = "appload"
            wait(300)
            shot(root, data.tag + "-3-details.png")
            root.detailName = ""
            root.overlay = "changes"
            shot(root, data.tag + "-4-changes.png")
            root.overlay = ""
            fake.emitEvent("op:prompt", { id: "x", request: { title: "Hashtable rebuilt", message: "How should the reMarkable interface start?", primaryAction: "start_with_mods", cancelText: "Not now",
                actions: [{ id: "start_with_mods", label: "Start with mods" }, { id: "start_stock", label: "Start without mods" }] } })
            shot(root, data.tag + "-5-prompt.png")
            root.showQr("appload", "https://github.com/asivery/rm-appload")
            shot(root, data.tag + "-6-qr.png")
        }

        // A mod the catalog does not list, as this app sideloaded: described from what Vellum has installed.
        function test_localDetails() {
            fake.install()
            fake.loadFixture(Qt.resolvedUrl("../../tests/fixtures/demo.json"), {
                "Backend.Snapshots": demoSnapshots(),
                "Backend.SafetySettings": { autoRollback: true, usedMB: 9, limitMB: 537, neededMB: 179, mods: 34, freeMB: 45000 },
                "ConnectionService.GetCurrentConnection": { deviceType: "rmpp", deviceId: "demo" },
                "DeviceService.GetDeviceInfo": deviceInfo("rmpp"),
                "PackagesService.GetInstalledPackagesWithVersions": { "vemanager": "0.1.0-r12", "appload": "0.6.0-r2" },
                "Backend.LocalPackageInfo": { name: "vemanager", version: "0.1.0-r12", description: "Browse, install, remove and upgrade mods on the tablet itself, without a computer",
                    webpage: "https://github.com/bjornwiberg/veManager", license: "GPL-3.0", size: "16 MiB", depends: ["appload"] },
                "PackagesService.GetPackageReleases": []
            })
            var root = createTemporaryObject(mainComponent, stage)
            fake.sayHello(0)
            tryVerify(function() { return findChild(root, "mods-view").app.installed["vemanager"] !== undefined }, 3000)
            root.detailName = "vemanager"
            wait(600)
            shot(root, "local-details.png")
        }

        // Mods that do not suit the tablet, last and dimmed behind "› N incompatible" (opened here).
        function test_incompatible() {
            var xhr = new XMLHttpRequest()
            xhr.open("GET", Qt.resolvedUrl("../../tests/fixtures/demo.json"), false); xhr.send()
            var list = JSON.parse(xhr.responseText).responses["PackagesService.GetPackages"]
            var ui = list.filter(function(p) { return (p.categories || []).indexOf("ui") >= 0 })
            var odd = [ui[ui.length - 1].name, ui[ui.length - 2].name]
            list = list.map(function(p) { return odd.indexOf(p.name) >= 0 ? Object.assign({}, p, { compatible: false, incompatibleReason: "device" }) : p })
            fake.install()
            fake.loadFixture(Qt.resolvedUrl("../../tests/fixtures/demo.json"), {
                "Backend.Snapshots": demoSnapshots(),
                "Backend.SafetySettings": { autoRollback: true, usedMB: 9, limitMB: 537, neededMB: 179, mods: 34, freeMB: 45000 },
                "ConnectionService.GetCurrentConnection": { deviceType: "rmpp", deviceId: "demo" },
                "DeviceService.GetDeviceInfo": deviceInfo("rmpp"),
                "PackagesService.GetPackages": list
            })
            var root = createTemporaryObject(mainComponent, stage)
            fake.sayHello(0)
            var mods = findChild(root, "mods-view")
            tryVerify(function() { return mods.app.packages.length > 0 }, 3000)
            mods.viewMode = "list"
            mods.select("category", "ui")
            wait(300)
            var flick = findChild(findChild(root, "discover-list"), "mod-list-flickable")
            flick.positionViewAtEnd(); wait(200)
            findChild(root, "discover-list").showIncompatible = true
            wait(200); flick.positionViewAtEnd(); wait(300)
            shot(root, "incompatible.png")
        }

        // Following a developer: their mods released since show in "From developers you follow", and Discover counts them.
        function test_follow() {
            var xhr = new XMLHttpRequest()
            xhr.open("GET", Qt.resolvedUrl("../../tests/fixtures/demo.json"), false); xhr.send()
            var r = JSON.parse(xhr.responseText).responses
            var installed = r["PackagesService.GetInstalledPackagesWithVersions"]
            var fresh = r["PackagesService.GetPackages"].filter(function(p) { return p.compatible && !p.hidden && p.firstReleased && installed[p.name] === undefined })
                .sort(function(a, b) { return b.firstReleased.localeCompare(a.firstReleased) })
            // Followed the day before that developer's newest mod came out.
            var dev = fresh[0].upstreamAuthor
            var followedAt = new Date(Date.parse(fresh.filter(function(p) { return p.upstreamAuthor === dev }).slice(-1)[0].firstReleased) - 86400000).toISOString()
            fake.install()
            fake.loadFixture(Qt.resolvedUrl("../../tests/fixtures/demo.json"), {
                "Backend.Snapshots": demoSnapshots(),
                "Backend.SafetySettings": { autoRollback: true, usedMB: 9, limitMB: 537, neededMB: 179, mods: 34, freeMB: 45000 },
                "ConnectionService.GetCurrentConnection": { deviceType: "rmpp", deviceId: "demo" },
                "DeviceService.GetDeviceInfo": deviceInfo("rmpp"),
                "PackagesService.GetFollows": [{ name: dev, followedAt: followedAt, seen: [] }]
            })
            var root = createTemporaryObject(mainComponent, stage)
            fake.sayHello(0)
            tryVerify(function() { return findChild(root, "mods-view").app.packages.length > 0 }, 3000)
            tryVerify(function() { return findChild(root, "mods-view").feed.length > 0 }, 3000)
            shot(root, "follow-overview.png")
        }

        // Automatic rollback (docs/port/USER-GUIDE.md, Snapshots and automatic rollback): saving the mods first, checking the interface,
        // undoing the changes when it crashes, the result, Apply blocked meanwhile; and the other ending, the interface staying up.
        function test_rollback() {
            fake.install()
            fake.loadFixture(Qt.resolvedUrl("../../tests/fixtures/demo.json"), {
                "Backend.Snapshots": demoSnapshots(),
                "Backend.SafetySettings": { autoRollback: true, usedMB: 9, limitMB: 537, neededMB: 179, mods: 34, freeMB: 45000 },
                "ConnectionService.GetCurrentConnection": { deviceType: "rmpp", deviceId: "demo" },
                "DeviceService.GetDeviceInfo": deviceInfo("rmpp"),
                "PackagesService.SimulateInstall": { packages: ["bettertoc-collapse"], requested: ["bettertoc-collapse"] },
                "Backend.ApplyPlan": "plan-1"
            })
            var root = createTemporaryObject(mainComponent, stage)
            fake.sayHello(0)
            var mods = findChild(root, "mods-view")
            tryVerify(function() { return mods.app.packages.length > 0 }, 3000)
            var app = mods.app
            mods.mode = "all"
            app.toggleInstall("bettertoc-collapse")
            wait(700)
            app.apply()
            wait(200)
            root.overlay = "applying"
            fake.emitEvent("snapshot:progress", { job: "plan-1", step: "Saving koreader 2026.07.1-r2" })
            shot(root, "rollback-1-saving.png")
            fake.emitEvent("plan:phase", { planId: "plan-1", phase: "install", operationId: "plan-1-install", names: ["bettertoc-collapse"] })
            fake.emitEvent("op:progress", { id: "plan-1-install", progress: { component: "bettertoc-collapse", status: "completed", message: "Installed bettertoc-collapse" } })
            var request = { device: "rmpp", remove: [], upgrade: [], install: ["bettertoc-collapse"] }
            var done = { planId: "plan-1", outcome: "succeeded", done: ["install"], request: request, startedAt: "2026-12-02T10:12:00Z", finishedAt: "2026-12-02T10:13:10Z",
                safety: { snapshot: "b", health: "checking" } }
            fake.emitEvent("plan:done", done)
            wait(300)
            shot(root, "rollback-2-checking.png")
            // Something else staged meanwhile cannot be applied until the check has finished.
            root.overlay = ""
            app.toggleInstall("bettertoc")
            wait(700)
            shot(root, "rollback-3-apply-blocked.png")
            app.toggleInstall("bettertoc")
            root.overlay = "applying"
            fake.emitEvent("plan:safety", Object.assign({}, done, { safety: { snapshot: "b", health: "rolling-back", message: "The interface crashed 2 times after the changes." } }))
            fake.emitEvent("snapshot:progress", { job: "plan-1", step: "Removing 1 mod the snapshot did not have" })
            wait(300)
            shot(root, "rollback-4-undoing.png")
            fake.emitEvent("plan:safety", Object.assign({}, done, { safety: { snapshot: "b", health: "rolled-back",
                message: "The interface crashed 2 times after the changes. veManager put back your mods as they were before (snapshot of 11:12)." } }))
            wait(300)
            shot(root, "rollback-5-undone-details.png")
            root.overlay = ""
            wait(300)
            shot(root, "rollback-6-undone.png")
            // The other ending: the interface stayed up, and this set became the known good one.
            fake.emitEvent("plan:safety", Object.assign({}, done, { safety: { snapshot: "b", health: "healthy" } }))
            root.overlay = "applying"
            wait(300)
            shot(root, "rollback-7-healthy.png")
        }

        function test_screens() {
            fake.install()
            fake.loadFixture(Qt.resolvedUrl("../../tests/fixtures/demo.json"), {
                "Backend.Snapshots": demoSnapshots(),
                "Backend.SafetySettings": { autoRollback: true, usedMB: 9, limitMB: 537, neededMB: 179, mods: 34, freeMB: 45000 },
                "ConnectionService.GetCurrentConnection": { deviceType: "rmpp", deviceId: "demo" },
                "DeviceService.GetDeviceInfo": deviceInfo("rmpp"),
                "DeviceService.GetUpdateServiceStatus": { enabled: true, running: true },
                "PackagesService.SimulateInstall": { packages: ["bettertoc", "bettertoc-collapse"], requested: ["bettertoc-collapse"] },
                "PackagesService.SimulateUninstall": { packages: ["koreader"] },
                "PackagesService.GetReadmeContent": "# AppLoad\n\nAppLoad is a xovi extension which lets you write custom applications for the rM tablets. See [the repository](https://github.com/asivery/rm-appload).\n\n## How to use\n\n- Put apps in /home/root/xovi/exthome/appload/\n- Swipe from the top center to close fullscreen apps\n\n```\nvellum add appload\n```",
                "Backend.ApplyPlan": "plan-1"
            })
            var root = createTemporaryObject(mainComponent, stage)
            fake.sayHello(0)
            tryVerify(function() { return findChild(root, "mods-view").app.packages.length > 0 }, 3000)
            var app = findChild(root, "mods-view").app
            shot(root, "1-discover.png")
            findChild(root, "chip-all").clicked()
            shot(root, "2-all.png")
            app.toggleInstall("bettertoc-collapse")
            app.toggleRemoval("koreader")
            wait(700)
            shot(root, "3-all-with-changes.png")
            findChild(root, "mods-view").tab = "installed"
            shot(root, "4-installed.png")
            findChild(root, "mods-view").tab = "upgrades"
            shot(root, "5-upgrades.png")
            root.section = "system"
            shot(root, "6-system.png")
            var sys = findChild(root, "system-view").scroller
            sys.contentY = Math.max(0, sys.contentHeight - sys.height)
            wait(300)
            shot(root, "6b-safety.png")
            sys.contentY = 0
            root.section = "mods"
            root.detailName = app.packages[0].name
            wait(300)
            shot(root, "7-details.png")
            root.detailName = ""
            root.overlay = "changes"
            shot(root, "8-changes.png")
            root.overlay = ""
            app.apply()
            wait(200)
            fake.emitEvent("plan:phase", { planId: "plan-1", phase: "remove", operationId: "plan-1-remove", names: ["koreader"] })
            fake.emitEvent("op:progress", { id: "plan-1-remove", progress: { component: "koreader", status: "completed", message: "Removing koreader" } })
            fake.emitEvent("op:progress", { id: "plan-1-install", progress: { component: "bettertoc", status: "installing", message: "Installing bettertoc (1/2)" } })
            fake.emitEvent("plan:phase", { planId: "plan-1", phase: "install", operationId: "plan-1-install", names: ["bettertoc-collapse"] })
            fake.emitEvent("op:progress", { id: "plan-1-install", progress: { component: "bettertoc", status: "installing", message: "Installing bettertoc (1/2)" } })
            shot(root, "9-applying.png")
            fake.emitEvent("op:prompt", { id: "plan-1-install", request: { title: "Hashtable rebuilt", message: "How should the reMarkable interface start?", primaryAction: "start_with_mods", cancelText: "Not now",
                actions: [{ id: "start_with_mods", label: "Start with mods" }, { id: "start_stock", label: "Start without mods" }] } })
            shot(root, "10-prompt.png")
            app.respond("start_with_mods")
            root.showQr("appload", "https://github.com/asivery/rm-appload")
            shot(root, "11-qr.png")
        }
    }
}
