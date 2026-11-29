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

    function install() {
        FakeAppLoad.reset()
        calls = []
        heldCalls = []
        FakeAppLoad.handler = handle
    }

    function handle(type, contents) {
        if (type !== 1)
            return
        var req = JSON.parse(contents)
        calls.push(req)
        if (held[req.method]) {
            heldCalls.push(req)
            return
        }
        Qt.callLater(answer, req)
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
