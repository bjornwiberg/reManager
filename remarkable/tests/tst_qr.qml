import QtQuick
import QtTest
import "../qml/components"
import "../qml/js/qr.mjs" as Qr

// Renders QR codes to PNG files for scripts/remarkable/test-qml.sh to decode with zbarimg, which checks them against what was encoded.
TestCase {
    id: testCase
    name: "QrCode"
    when: windowShown
    width: 700; height: 700

    // Shared with tools/check-qr.py.
    property var samples: {
        var xhr = new XMLHttpRequest()
        xhr.open("GET", Qt.resolvedUrl("fixtures/qr-samples.json"), false)
        xhr.send()
        return JSON.parse(xhr.responseText)
    }

    Component { id: codeComponent; QrCode { width: 600 } }

    function test_capacityMatchesTheStandard() {
        // Byte-mode capacities at level M, versions 1-10 (ISO/IEC 18004, table 7).
        var expected = [14, 26, 42, 62, 84, 106, 122, 152, 180, 213]
        for (var v = 1; v <= 10; v++)
            compare(Qr.capacity(v), expected[v - 1], "version " + v)
    }

    function test_tooLongThrows() {
        var threw = false
        try { Qr.encode("x".repeat(214)) } catch (e) { threw = true }
        verify(threw)
    }

    function test_versionAndSize() {
        var m = Qr.encode("https://github.com/asivery/rm-appload")
        compare(m.version, 3)
        compare(m.size, 29)
        // Finder pattern corners are dark, their separators light.
        verify(m.modules[0][0] && m.modules[0][m.size - 1] && m.modules[m.size - 1][0])
        verify(!m.modules[7][7])
    }

    function test_renderForDecoding() {
        verify(samples.length > 0)
        for (var i = 0; i < samples.length; i++) {
            var code = createTemporaryObject(codeComponent, testCase, { text: samples[i] })
            compare(code.error, "")
            waitForRendering(code)
            var done = false
            var path = "/tmp/qr/sample-" + i + ".pgm"
            code.grabToImage(function(result) { verify(result.saveToFile(path)); done = true })
            tryVerify(function() { return done }, 5000)
        }
    }
}
