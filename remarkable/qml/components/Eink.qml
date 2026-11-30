pragma Singleton
import QtQuick

// Clearing ghosting on the e-ink panel when a page or view changes. The panel updates only the pixels that change, with a fast waveform
// that leaves traces of what was there; xochitl clears them with its GhostBuster (xofm.libs.ghostbuster: forceClearNow, viewChange),
// as on its own page turns. AppLoad runs this app's QML in xochitl's engine, so the app looks for it there, the first time it is needed,
// in the ways xochitl's QML reaches it, and logs which one worked. Where there is none (the tests, a desktop Qt), a short full-screen
// black flash (Main.qml) does the same job: every pixel changes twice.
QtObject {
    id: eink

    // Shown by Main.qml over everything while true.
    property bool flashing: false
    property var ghostBuster: null
    property bool resolved: false
    property string found: ""

    function resolve() {
        if (resolved)
            return
        resolved = true
        var candidates = [
            function() { return typeof ghostBuster !== "undefined" ? ghostBuster : null },
            function() { return Qt.createQmlObject("import QtQuick\nimport xofm.libs.ghostbuster\nQtObject { property var gb: GhostBuster }", eink, "eink-probe").gb },
            function() { return Qt.createQmlObject("import QtQuick\nimport xofm.libs.ghostbuster\nGhostBuster {}", eink, "eink-probe") }
        ]
        var names = ["context property ghostBuster", "singleton GhostBuster", "GhostBuster object"]
        for (var i = 0; i < candidates.length; i++) {
            try {
                var gb = candidates[i]()
                if (gb && (typeof gb.forceClearNow === "function" || typeof gb.viewChange === "function")) {
                    ghostBuster = gb
                    found = names[i]
                    break
                }
            } catch (e) {
                var why = e.qmlErrors && e.qmlErrors.length ? e.qmlErrors[0].message : String(e.message || e).split("\n")[0]
                console.log("eink: no " + names[i] + ": " + why)
            }
        }
        if (ghostBuster) {
            var members = []
            for (var key in ghostBuster) members.push(key)
            console.log("eink: using xochitl's " + found + "; members: " + members.join(", "))
        } else {
            console.log("eink: xochitl's GhostBuster not reachable; using a black flash")
        }
    }

    // After the new page has been drawn. A new page or view is also where typing ends.
    function clear(reason) {
        Keyboard.hide()
        pending.restart()
    }

    property Timer pending: Timer {
        interval: 60
        onTriggered: {
            eink.resolve()
            if (eink.ghostBuster && typeof eink.ghostBuster.forceClearNow === "function") {
                try {
                    eink.ghostBuster.forceClearNow()
                    return
                } catch (e) {
                    console.log("eink: forceClearNow failed: " + e)
                }
            }
            eink.flashing = true
            flashEnd.restart()
        }
    }
    property Timer flashEnd: Timer {
        interval: 150
        onTriggered: eink.flashing = false
    }
}
