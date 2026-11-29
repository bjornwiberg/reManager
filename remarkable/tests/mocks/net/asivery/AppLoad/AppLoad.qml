import QtQuick

// Stands in for AppLoad's AppLoad element (src/AppLoad.h) in tests: the same applicationID, sendMessage, terminate and
// messageReceived. What the frontend sends goes to FakeAppLoad, which the test's fake backend answers through.
Item {
    id: endpoint
    property string applicationID
    signal messageReceived(int type, string contents)

    function sendMessage(type, contents) {
        FakeAppLoad.record(endpoint, type, contents)
    }

    function terminate() {
        FakeAppLoad.terminateCount++
    }

    Component.onCompleted: FakeAppLoad.attach(endpoint)
    Component.onDestruction: FakeAppLoad.detach(endpoint)
}
