import QtQuick
import QtTest
import net.asivery.AppLoad 1.0

// Every QML file of the app compiles: a type that does not exist, an import that is missing or an attached object Qt does not have
// stops a file from loading, and AppLoad then shows nothing ("Type Button unavailable" on the tablet). The list is the files
// scripts/remarkable/test-qml.sh found (tests/qml-files.json); the image runs the tablet's Qt version (tools/Dockerfile).
TestCase {
    name: "Load"

    function test_everyFileCompiles() {
        var xhr = new XMLHttpRequest()
        xhr.open("GET", Qt.resolvedUrl("qml-files.json"), false)
        xhr.send()
        var files = JSON.parse(xhr.responseText)
        verify(files.length > 20, "found " + files.length + " QML files")
        var broken = []
        for (var i = 0; i < files.length; i++) {
            var component = Qt.createComponent(Qt.resolvedUrl("../" + files[i]))
            if (component.status !== Component.Ready)
                broken.push(files[i] + ": " + component.errorString().trim())
        }
        compare(broken, [], "QML files that do not compile")
    }
}
