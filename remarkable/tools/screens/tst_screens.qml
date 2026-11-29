import QtQuick
import QtTest
import net.asivery.AppLoad 1.0
import "../../tests"
import "../../qml"

// Renders the main screens against the recorded responses to PNG, for comparing with the mockups (scripts/remarkable/screenshots.sh).
// Not part of the test suite.
Item {
    id: stage
    width: 810; height: 1080
    TestCase {
        name: "Screens"; when: windowShown
        FakeBackend { id: fake }
        Component { id: mainComponent; Main { width: 810; height: 1080 } }

        function shot(root, file) {
            wait(150)
            var done = false
            root.grabToImage(function(r) { r.saveToFile("/out/" + file); done = true })
            tryVerify(function() { return done }, 5000)
        }

        // The Paper Pro Move: a narrower screen, the same sizes per touch target (Main.qml floors the scale).
        function test_move() {
            fake.install()
            fake.loadFixture(Qt.resolvedUrl("../../tests/fixtures/demo.json"), {
                "ConnectionService.GetCurrentConnection": { deviceType: "rmppmove", deviceId: "demo" },
                "DeviceService.GetUpdateServiceStatus": { enabled: true, running: true },
                "PackagesService.SimulateInstall": { packages: ["bettertoc-collapse"], requested: ["bettertoc-collapse"] }
            })
            var root = createTemporaryObject(mainComponent, stage, { width: 954, height: 1696 })
            fake.sayHello(0)
            var app = findChild(root, "mods-view").app
            tryVerify(function() { return app.packages.length > 0 }, 3000)
            findChild(root, "mods-view").mode = "all"
            app.toggleInstall("bettertoc-collapse")
            wait(700)
            shot(root, "move-1-all.png")
            root.section = "system"
            shot(root, "move-2-system.png")
        }

        function test_screens() {
            fake.install()
            fake.loadFixture(Qt.resolvedUrl("../../tests/fixtures/demo.json"), {
                "ConnectionService.GetCurrentConnection": { deviceType: "rmpp", deviceId: "demo" },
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
