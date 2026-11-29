import QtQuick
import QtTest
import net.asivery.AppLoad 1.0
import ".."
import "../qml"

// M6: the same frontend on each model's screen (AppLoad gives the app the whole screen with aspectRatio "auto"). Sizes scale from the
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
                { tag: "Paper Pro Move", width: 954, height: 1696, device: "rmppmove" }
            ]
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
            var list = findChild(root, "discover-list")
            verify(list.perPage >= 3, "only " + list.perPage + " rows a page")
            verify(findChild(root, "changes-bar").visible)
            compare(overflowing(root, data.width, ""), [], "items past the right edge")

            root.section = "system"
            wait(100)
            var system = findChild(root, "system-view")
            if (system.paged) {
                verify(data.width < 1404, "only a narrow screen pages the System view")
                system.page = 1
                wait(50)
            }
            var command = findChild(root, "reenable-command")
            verify(command.visible, "the re-enable command is shown")
            var bottom = command.mapToItem(null, 0, command.height).y
            verify(bottom <= data.height, "the System view ends at " + Math.round(bottom) + ", past the screen's " + data.height)
            compare(overflowing(root, data.width, ""), [], "items past the right edge in System")
        }
    }
}
