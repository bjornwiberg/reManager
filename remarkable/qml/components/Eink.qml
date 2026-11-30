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
    property bool reported: false

    function resolve() {
        if (resolved)
            return
        resolved = true
        var candidates = [
            // xochitl's own QML reaches it as root.ghostBuster: a property of an item above this app's root.
            function() {
                for (var p = Keyboard.root ? Keyboard.root.parent : null; p; p = p.parent)
                    if (p.ghostBuster !== undefined && p.ghostBuster)
                        return p.ghostBuster
                return null
            },
            function() { return typeof ghostBuster !== "undefined" ? ghostBuster : null },
            function() { return Qt.createQmlObject("import QtQuick\nimport xofm.libs.ghostbuster\nQtObject { property var gb: GhostBuster }", eink, "eink-probe").gb },
            function() { return Qt.createQmlObject("import QtQuick\nimport xofm.libs.ghostbuster\nGhostBuster {}", eink, "eink-probe") }
        ]
        var names = ["ghostBuster of a parent item", "context property ghostBuster", "singleton GhostBuster", "GhostBuster object"]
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
            // What there is to go on next time: the items above the app, and GhostBuster's enums if the type is there.
            var chain = []
            for (var p = Keyboard.root ? Keyboard.root.parent : null; p && chain.length < 12; p = p.parent)
                chain.push(String(p).split("(")[0] + (p.objectName ? "#" + p.objectName : ""))
            console.log("eink: xochitl's GhostBuster not reachable; using a black flash. Parents: " + chain.join(" < "))
            try {
                var type = Qt.createQmlObject("import QtQuick\nimport xofm.libs.ghostbuster\nQtObject { property var t: GhostBuster }", eink, "eink-probe").t
                var keys = []
                for (var k in type) keys.push(k + "=" + type[k])
                console.log("eink: GhostBuster type: " + keys.join(", "))
            } catch (e) {}
        }
    }

    // After the new page has been drawn. A new page or view is also where typing ends.
    // After a scroll, a moment longer, so a few quick swipes end in one clear.
    function clear(reason) {
        Keyboard.hide()
        pending.interval = reason === "scroll" ? 500 : 60
        pending.restart()
    }

    property Timer pending: Timer {
        interval: 60
        onTriggered: {
            eink.resolve()
            // forceClearNow(key): the key names who asks (xochitl's metadata on OS 3.28). With the GhostBuster there, the black flash
            // is never used: on the colour panel it leaves colour ghosting of its own.
            if (eink.ghostBuster) {
                try {
                    eink.ghostBuster.forceClearNow("remanager")
                } catch (e) {
                    if (!eink.reported) console.log("eink: forceClearNow failed: " + e)
                    eink.reported = true
                }
                return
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
