import QtQuick
import QtTest
import net.asivery.AppLoad 1.0
import "../.."
import "../../qml"
import ".."

// How long opening a list takes, with a catalog the size of the tablet's. Building every card or row at once took 0.4 to 2.2 s here
// and many times that on a Paper Pro; lists now create what is on screen. The limit is far above today's tens of ms, to catch that
// coming back, not to measure the tablet.
Item {
    id: stage
    width: 1620; height: 2160
    TestCase {
        name: "Perf"; when: windowShown
        FakeBackend { id: fake }
        Component { id: mainComponent; Main { width: 1620; height: 2160 } }
        function measure(label, change) {
            var t0 = Date.now()
            change()
            wait(0)
            var took = Date.now() - t0
            console.log("PERF " + label + ": " + took + " ms")
            verify(took < 1000, label + " took " + took + " ms")
        }
        function test_open() {
            fake.install()
            // The tablet's catalog is about 220 mods; the demo has 40, so it is copied out to about 240.
            var xhr = new XMLHttpRequest()
            xhr.open("GET", Qt.resolvedUrl("../fixtures/demo.json"), false); xhr.send()
            var base = JSON.parse(xhr.responseText).responses["PackagesService.GetPackages"], many = []
            for (var k = 0; k < 6; k++)
                base.forEach(function(p) { many.push(Object.assign({}, p, { name: p.name + (k ? "-" + k : ""), upstreamAuthor: (p.upstreamAuthor || "x") + (k % 3) })) })
            fake.loadFixture(Qt.resolvedUrl("../fixtures/demo.json"), {
                "ConnectionService.GetCurrentConnection": { deviceType: "rmpp", deviceId: "demo" },
                "PackagesService.GetPackages": many
            })
            var root = createTemporaryObject(mainComponent, stage)
            fake.sayHello(0)
            var mods = findChild(root, "mods-view")
            tryVerify(function() { return mods.app.packages.length > 0 }, 3000)
            wait(500)
            measure("all, cards", function() { mods.mode = "all" })
            measure("overview", function() { mods.select("overview") })
            measure("all developers", function() { mods.navigateTo({ devView: "all" }) })
            measure("a developer", function() { mods.navigateTo({ devView: mods.developers[0].name }) })
            mods.select("overview")
            mods.viewMode = "list"
            measure("all, rows", function() { mods.mode = "all" })
        }
    }
}
