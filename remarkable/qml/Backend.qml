import QtQuick
import net.asivery.AppLoad 1.0

// The frontend's side of the backend protocol (docs/port/M2-backend.md): calls with ids and their results, every service event, and
// AppLoad's own messages. Messages over 64 KiB arrive as parts (type 1073741824) and are put back together here, as internal/appload does.
Item {
    id: backend

    property string applicationID: "vemanager"
    // Set by backend:hello, which the backend sends when this frontend attaches.
    property bool ready: false
    property string version: ""
    property int operationsAtHello: 0

    readonly property int msgCall: 1
    readonly property int msgResult: 2
    readonly property int msgEvent: 3
    readonly property int typePart: 1073741824
    readonly property int typeTerminate: -1
    // Characters per outgoing part: at most 4 bytes each in UTF-8, so a part stays under the backend's 64 KiB.
    readonly property int partChars: 16000

    property int nextId: 1
    property var pending: ({})
    property string partsSoFar: ""

    signal event(string name, var data)
    signal hello(var info)
    signal terminated()

    // call sends Service.Method with its arguments, as in frontend/bindings, and calls onResult(result) or onError(error), where error is
    // Wails' CallError: {message, kind, cause}. It returns the call's id.
    function call(method, args, onResult, onError) {
        var id = nextId++
        pending[id] = { method: method, ok: onResult, err: onError }
        send(msgCall, JSON.stringify({ id: id, method: method, args: args || [] }))
        return id
    }

    function send(type, text) {
        var rest = text
        while (rest.length > partChars) {
            var cut = partChars
            // Never between the halves of a surrogate pair, which would not survive the trip to UTF-8 on its own.
            var code = rest.charCodeAt(cut - 1)
            if (code >= 0xD800 && code <= 0xDBFF)
                cut--
            endpoint.sendMessage(typePart, rest.substring(0, cut))
            rest = rest.substring(cut)
        }
        endpoint.sendMessage(type, rest)
    }

    // terminate stops the backend and unloads every frontend of the app; only for when no operation runs (handover, M4).
    function terminate() {
        endpoint.terminate()
    }

    function receive(type, contents) {
        if (type === typePart) {
            partsSoFar += contents
            return
        }
        if (partsSoFar.length > 0) {
            contents = partsSoFar + contents
            partsSoFar = ""
        }
        if (type === typeTerminate) {
            terminated()
            return
        }
        var message
        try {
            message = JSON.parse(contents)
        } catch (e) {
            console.warn("backend: bad message of type " + type + ": " + e)
            return
        }
        if (type === msgResult) {
            var waiting = pending[message.id]
            if (!waiting)
                return
            delete pending[message.id]
            if (message.error !== undefined) {
                if (waiting.err)
                    waiting.err(message.error)
                else
                    console.warn("backend: " + waiting.method + " failed: " + message.error.message)
            } else if (waiting.ok) {
                waiting.ok(message.result === undefined ? null : message.result)
            }
        } else if (type === msgEvent) {
            if (message.name === "backend:hello") {
                version = message.data.version
                operationsAtHello = message.data.operations || 0
                ready = true
                hello(message.data)
            }
            event(message.name, message.data)
        }
    }

    function pendingCount() {
        return Object.keys(pending).length
    }

    AppLoad {
        id: endpoint
        applicationID: backend.applicationID
        onMessageReceived: function(type, contents) { backend.receive(type, contents) }
    }
}
