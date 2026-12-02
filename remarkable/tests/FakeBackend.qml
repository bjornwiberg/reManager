import QtQuick
import net.asivery.AppLoad 1.0

// A scripted backend for tests. responses maps "Service.Method" to a value, to a function(args) returning one, or to
// {error: {message, kind}}. Calls are answered on the next event-loop turn, as the real backend answers asynchronously.
QtObject {
    id: fake
    property var responses: ({})
    property var calls: []
    // When set, calls to methods in it are held until release(method) answers them.
    property var held: ({})
    property var heldCalls: []

    // loadFixture sets responses from a file recorded by TestWriteQMLFixtures, plus what the bridge itself answers.
    function loadFixture(url, overrides) {
        var xhr = new XMLHttpRequest()
        xhr.open("GET", url, false)
        xhr.send()
        var r = JSON.parse(xhr.responseText).responses
        r["Backend.Status"] = { version: "test", frontends: 1, operations: [], plan: null }
        r["Backend.LastPlan"] = null
        r["Backend.LastOperation"] = null
        r["Backend.ClearLastPlan"] = null
        r["Backend.Snapshots"] = []
        r["Backend.SafetySettings"] = { autoRollback: true }
        r["Backend.LastSnapshotJob"] = null
        r["Backend.ClearLastSnapshotJob"] = null
        for (var k in (overrides || {}))
            r[k] = overrides[k]
        responses = r
    }

    function install() {
        FakeAppLoad.reset()
        calls = []
        heldCalls = []
        queued = []
        FakeAppLoad.handler = handle
    }

    // Answers wait for the next event-loop turn. Not one Qt.callLater per call: it runs only the last of several calls to the same
    // function made in one turn, which would drop every answer but one.
    property var queued: []
    function handle(type, contents) {
        if (type !== 1)
            return
        var req = JSON.parse(contents)
        calls.push(req)
        if (held[req.method]) {
            heldCalls.push(req)
            return
        }
        queued.push(req)
        Qt.callLater(flush)
    }

    function flush() {
        var batch = queued
        queued = []
        for (var i = 0; i < batch.length; i++)
            answer(batch[i])
    }

    function answer(req) {
        var response = responses[req.method]
        var reply = { id: req.id }
        if (response === undefined) {
            reply.error = { message: "unknown method: " + req.method, kind: "ReferenceError" }
        } else {
            var value = typeof response === "function" ? response(req.args) : response
            if (value !== null && typeof value === "object" && value.error !== undefined && Object.keys(value).length === 1)
                reply.error = value.error
            else
                reply.result = value === undefined ? null : value
        }
        FakeAppLoad.deliver(2, JSON.stringify(reply))
    }

    function release(method) {
        var still = []
        for (var i = 0; i < heldCalls.length; i++) {
            if (heldCalls[i].method === method) answer(heldCalls[i])
            else still.push(heldCalls[i])
        }
        heldCalls = still
    }

    function emitEvent(name, data) {
        FakeAppLoad.deliver(3, JSON.stringify({ name: name, data: data === undefined ? null : data }))
    }

    function sayHello(operations) {
        emitEvent("backend:hello", { version: "test", frontends: 1, operations: operations || 0 })
    }

    function callsTo(method) {
        return calls.filter(function(c) { return c.method === method })
    }
}
