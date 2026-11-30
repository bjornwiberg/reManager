import QtQuick
import QtTest
import net.asivery.AppLoad 1.0
import ".."
import "../qml"

TestCase {
    id: testCase
    name: "Backend"
    when: windowShown

    FakeBackend { id: fake }
    Component { id: backendComponent; Backend {} }

    function makeBackend() {
        fake.install()
        return createTemporaryObject(backendComponent, testCase)
    }

    function test_callAndResult() {
        var backend = makeBackend()
        fake.responses = { "DeviceService.GetDeviceArchitecture": function(args) { return args[0] === "rmpp" ? "aarch64" : "armv7l" } }
        var got = null
        backend.call("DeviceService.GetDeviceArchitecture", ["rmpp"], function(r) { got = r })
        tryVerify(function() { return got === "aarch64" })
        compare(backend.pendingCount(), 0)
        var sent = JSON.parse(FakeAppLoad.sent[0].contents)
        compare(FakeAppLoad.sent[0].type, 1)
        compare(sent.method, "DeviceService.GetDeviceArchitecture")
        compare(sent.args, ["rmpp"])
    }
    function test_resultsMatchTheirCallsOutOfOrder() {
        var backend = makeBackend()
        fake.held = { "Slow.Method": true }
        fake.responses = { "Slow.Method": "slow", "Fast.Method": "fast" }
        var order = []
        backend.call("Slow.Method", [], function(r) { order.push(r) })
        backend.call("Fast.Method", [], function(r) { order.push(r) })
        tryVerify(function() { return order.length === 1 })
        fake.release("Slow.Method")
        tryVerify(function() { return order.length === 2 })
        compare(order, ["fast", "slow"])
    }

    function test_errorGoesToTheErrorCallback() {
        var backend = makeBackend()
        var error = null
        backend.call("ShellService.StartShell", [], function() { fail("no result expected") }, function(e) { error = e })
        tryVerify(function() { return error !== null })
        compare(error.kind, "ReferenceError")
        verify(error.message.indexOf("ShellService.StartShell") >= 0)
    }

    function test_nullResult() {
        var backend = makeBackend()
        fake.responses = { "OperationsService.CancelOperation": null }
        var called = false, value = "unset"
        backend.call("OperationsService.CancelOperation", ["op"], function(r) { called = true; value = r })
        tryVerify(function() { return called })
        compare(value, null)
    }

    function test_eventsAndHello() {
        var backend = makeBackend()
        var events = []
        backend.event.connect(function(name, data) { events.push(name) })
        compare(backend.ready, false)
        fake.sayHello(2)
        compare(backend.ready, true)
        compare(backend.version, "test")
        compare(backend.operationsAtHello, 2)
        fake.emitEvent("op:done", { id: "x", ok: true })
        compare(events, ["backend:hello", "op:done"])
    }

    // A long message arrives as parts and the last piece under its own type.
    function test_reassemblesParts() {
        var backend = makeBackend()
        var data = null
        backend.event.connect(function(name, d) { if (name === "big") data = d })
        var text = JSON.stringify({ name: "big", data: { text: "åäö".repeat(30000) } })
        var cut1 = 20000, cut2 = 50000
        FakeAppLoad.deliver(1073741824, text.substring(0, cut1))
        FakeAppLoad.deliver(1073741824, text.substring(cut1, cut2))
        FakeAppLoad.deliver(3, text.substring(cut2))
        verify(data !== null)
        compare(data.text.length, 90000)
        fake.emitEvent("small", { a: 1 })
        compare(backend.partsSoFar, "")
    }

    // A long call goes out in parts that each stay under the backend's 64 KiB, never splitting a surrogate pair.
    function test_splitsLongCalls() {
        var backend = makeBackend()
        FakeAppLoad.handler = null
        var longText = "x".repeat(15999) + "😀" + "y".repeat(40000)
        backend.call("SystemService.UpdateSettings", [{ note: longText }])
        verify(FakeAppLoad.sent.length > 1)
        var whole = ""
        for (var i = 0; i < FakeAppLoad.sent.length; i++) {
            var part = FakeAppLoad.sent[i]
            compare(part.type, i < FakeAppLoad.sent.length - 1 ? 1073741824 : 1)
            verify(part.contents.length <= backend.partChars)
            var last = part.contents.charCodeAt(part.contents.length - 1)
            verify(!(last >= 0xD800 && last <= 0xDBFF), "part " + i + " ends inside a surrogate pair")
            whole += part.contents
        }
        compare(JSON.parse(whole).args[0].note, longText)
    }

    function test_terminate() {
        var backend = makeBackend()
        var terminated = false
        backend.terminated.connect(function() { terminated = true })
        backend.terminate()
        compare(FakeAppLoad.terminateCount, 1)
        FakeAppLoad.deliver(-1, "close")
        verify(terminated)
    }

    function test_badMessageIsIgnored() {
        var backend = makeBackend()
        ignoreWarning(/bad message of type 3/)
        FakeAppLoad.deliver(3, "{not json")
        var got = null
        fake.responses = { "A.B": 1 }
        backend.call("A.B", [], function(r) { got = r })
        tryVerify(function() { return got === 1 })
    }
}
