import QtQuick
import QtTest
import net.asivery.AppLoad 1.0
import ".."
import "../qml"
import "../qml/components"

// M6: the same frontend on each model's screen, upright and in landscape (AppLoad gives the app the whole screen with aspectRatio "auto"). Sizes scale from the
// mockups by width; nothing may spill past the right edge, touch targets stay at least 88 px, and a page holds several rows.
Item {
    id: stage
    width: 1620
    height: 2160

    TestCase {
        id: testCase
        name: "Devices"
        when: windowShown

        FakeBackend { id: fake }
        Component { id: mainComponent; Main {} }

        function test_screens_data() {
            return [
                { tag: "Paper Pro", width: 1620, height: 2160, device: "rmpp" },
                { tag: "reMarkable 2", width: 1404, height: 1872, device: "rm2" },
                { tag: "reMarkable 1", width: 1404, height: 1872, device: "rm1" },
                { tag: "Paper Pro Move", width: 954, height: 1696, device: "rmppmove" },
                { tag: "Paper Pro landscape", width: 2160, height: 1620, device: "rmpp" },
                { tag: "reMarkable 2 landscape", width: 1872, height: 1404, device: "rm2" },
                { tag: "Paper Pro Move landscape", width: 1696, height: 954, device: "rmppmove" }
            ]
        }

        // Turning the tablet: the same window goes from landscape to portrait and back, and the layout follows each time.
        function test_rotation() {
            fake.install()
            fake.loadFixture(Qt.resolvedUrl("fixtures/demo.json"), {
                "ConnectionService.GetCurrentConnection": { deviceType: "rmpp", deviceId: "x" },
                "DeviceService.GetUpdateServiceStatus": { enabled: true, running: true }
            })
            var root = createTemporaryObject(mainComponent, stage, { width: 2160, height: 1620 })
            fake.sayHello(0)
            tryVerify(function() { return findChild(root, "mods-view").app.packages.length > 0 }, 3000)
            findChild(root, "mods-view").mode = "all"
            var sizes = [[1872, 1404], [1620, 2160], [1872, 1404], [1404, 1872]]
            for (var i = 0; i < sizes.length; i++) {
                root.width = sizes[i][0]; root.height = sizes[i][1]
                wait(200)
                compare(overflowing(root, root.width, ""), [], "items past the right edge at " + sizes[i])
                var sort = findChild(root, "sort-button")
                var right = sort.mapToItem(null, sort.width, 0).x
                verify(right <= root.width - 60, "Sort ends at " + Math.round(right) + " at " + sizes[i])
            }
        }

        // Every visible item inside the root, by objectName, must end within the screen's width.
        function overflowing(item, width, path) {
            var out = []
            for (var i = 0; i < item.children.length; i++) {
                var child = item.children[i]
                if (!child.visible || child.width === 0)
                    continue
                var right = child.mapToItem(null, child.width, 0).x
                if (right > width + 1 && child.objectName)
                    out.push(child.objectName + " ends at " + Math.round(right))
                out = out.concat(overflowing(child, width, path))
            }
            return out
        }

        function test_screens(data) {
            fake.install()
            fake.loadFixture(Qt.resolvedUrl("fixtures/demo.json"), {
                "ConnectionService.GetCurrentConnection": { deviceType: data.device, deviceId: "x" },
                "DeviceService.GetUpdateServiceStatus": { enabled: true, running: true },
                "PackagesService.SimulateInstall": { packages: ["a"], requested: ["a"] }
            })
            var root = createTemporaryObject(mainComponent, stage, { width: data.width, height: data.height })
            fake.sayHello(0)
            var app = findChild(root, "mods-view").app
            tryVerify(function() { return app.packages.length > 0 }, 3000)
            compare(findChild(root, "device-name").text, { rmpp: "Paper Pro", rm2: "reMarkable 2", rm1: "reMarkable 1", rmppmove: "Paper Pro Move" }[data.device])

            var close = findChild(root, "close-button")
            verify(close.height >= 88, "Close is " + close.height + " px high")
            findChild(root, "mods-view").mode = "all"
            app.toggleInstall(app.packages[5].name)
            wait(600)
            // Cards (the default): a whole row of them fits; then rows, as many as the screen allows.
            var cards = findChild(root, "discover-list")
            // The first card shown (cards are created as they come on screen).
            tryVerify(function() { return cards.itemAtIndex(0) !== null }, 2000)
            var firstCard = cards.itemAtIndex(0).children[0]
            verify(firstCard && firstCard.height <= cards.height, "a card fits on screen")
            // Columns follow the width, up to three: three on a Paper Pro on its side.
            if (data.tag === "Paper Pro landscape") compare(cards.columns, 3, "three columns, at most")
            if (data.tag === "Paper Pro Move") compare(cards.columns, 1)
            findChild(root, "mods-view").viewMode = "list"
            wait(200)
            var list = findChild(root, "discover-list")
            // Three rows on screen, except on a screen too short for three at 88 px touch targets (the Move in landscape, 564 at the scale's floor).
            var u = Math.max(Math.min(data.width / 810, data.height / 1080), 88 / 52)
            var rows = data.height / u < 600 ? 2 : 3
            verify(list.visibleRows >= rows, "only " + list.visibleRows + " rows on screen")
            verify(findChild(root, "changes-bar").visible)
            compare(overflowing(root, data.width, ""), [], "items past the right edge")

            root.section = "system"
            wait(100)
            var system = findChild(root, "system-view")
            verify(findChild(root, "attention-updates").visible)
            // The last item of each group can be brought on screen (the view scrolls when taller than the screen).
            var lasts = ["fact-Time zone", "mod-commands"]
            for (var p = 0; p < 2; p++) {
                var item = findChild(root, lasts[p])
                // The view scrolls when taller than the screen: brought into view first, as by hand.
                var sc = system.scroller
                if (sc.interactive) {
                    sc.contentY = Math.max(0, Math.min(sc.contentHeight - sc.height, item.mapToItem(sc.contentItem, 0, 0).y - Theme.px(20)))
                    wait(50)
                }
                verify(item.visible, lasts[p] + " is shown")
                var bottom = item.mapToItem(null, 0, item.height).y
                var limit = data.height
                verify(bottom <= limit, lasts[p] + " ends at " + Math.round(bottom) + ", past " + Math.round(limit))
            }
            compare(overflowing(root, data.width, ""), [], "items past the right edge in System")

            // Mod details: the project link and the start of the README are on screen.
            root.section = "mods"
            root.detailName = "appload"
            wait(300)
            var details = findChild(root, "details-view")
            var qr = findChild(details, "project-qr")
            verify(qr.visible)
            var readme = findChild(details, "readme-state")
            var readmeBottom = readme.mapToItem(null, 0, readme.height).y
            verify(readmeBottom <= data.height, "the README starts at " + Math.round(readmeBottom) + ", past the screen's " + data.height)
            compare(overflowing(details, data.width, ""), [], "items past the right edge in the details")
        }
    }
}
