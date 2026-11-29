pragma Singleton
import QtQuick

// AppLoad's side in tests: keeps what the frontend sent and delivers messages to the attached endpoints.
QtObject {
    property var sent: []
    property var endpoints: []
    property int terminateCount: 0
    // handler(type, contents) is called for every message a frontend sends; a FakeBackend sets it.
    property var handler: null

    function attach(endpoint) { endpoints.push(endpoint) }
    function detach(endpoint) {
        var i = endpoints.indexOf(endpoint)
        if (i >= 0) endpoints.splice(i, 1)
    }
    function record(endpoint, type, contents) {
        sent.push({ type: type, contents: contents })
        if (handler) handler(type, contents)
    }
    function deliver(type, contents) {
        for (var i = 0; i < endpoints.length; i++)
            endpoints[i].messageReceived(type, contents)
    }
    function reset() {
        sent = []
        handler = null
        terminateCount = 0
    }
}
