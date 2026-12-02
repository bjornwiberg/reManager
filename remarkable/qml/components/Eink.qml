pragma Singleton
import QtQuick

// Ghosting on the e-ink panel. The panel updates only the pixels that change, with fast waveforms that can leave traces of what was
// there. xochitl's own screens do not flash the whole screen for that: after drawing they ask the framebuffer to remove ghosting in
// the background (EPFramebuffer.scheduleGhostRemoval), and keep a full clear (GhostBuster.forceClearNow) for when one is really needed.
// AppLoad runs this app's QML in xochitl's engine, so the app uses the same, found the first time it is needed (logged):
//
//   - after a scroll: nothing (scheduleGhostRemoval would redraw the whole screen, flashing everything above the list);
//   - after a page turn or a view change: scheduleGhostRemoval;
//   - only where that is missing, a page turn or view change asks GhostBuster for a full clear;
//   - where neither is there (the tests, a desktop Qt), a short black flash (Main.qml) stands in, so the tests see the call.
QtObject {
    id: eink

    // Shown by Main.qml over everything while true.
    property bool flashing: false
    property var framebuffer: null
    property var ghostBuster: null
    property bool resolved: false
    property bool reported: false

    function probe(uri, body) {
        try {
            return Qt.createQmlObject("import QtQuick\nimport " + uri + "\nQtObject { property var v: " + body + " }", eink, "eink-probe").v
        } catch (e) {
            return null
        }
    }

    function resolve() {
        if (resolved)
            return
        resolved = true
        // EPFramebuffer, the way xochitl's QML names it; the module it is in is not known for certain.
        var uris = ["xofm.libs.epaper", "common", "device", "com.remarkable"]
        for (var i = 0; i < uris.length && !framebuffer; i++) {
            var fb = probe(uris[i], "EPFramebuffer")
            if (fb && typeof fb.scheduleGhostRemoval === "function") {
                framebuffer = fb
                console.log("eink: EPFramebuffer from " + uris[i])
            }
        }
        // GhostBuster: xochitl's QML reaches it as root.ghostBuster, a property of an item above this app.
        for (var p = Keyboard.root ? Keyboard.root.parent : null; p && !ghostBuster; p = p.parent)
            if (p.ghostBuster !== undefined && p.ghostBuster)
                ghostBuster = p.ghostBuster
        console.log("eink: scheduleGhostRemoval " + (framebuffer ? "found" : "not found") + "; GhostBuster " + (ghostBuster ? "found" : "not found"))
        // For the next step: what ScreenModeItem (xochitl marks areas of the screen as UI, Content, Animation…) offers.
        var item = probe("xofm.libs.epaper", "ScreenModeItem")
        if (item) {
            var keys = []
            for (var k in item) keys.push(k + (typeof item[k] === "number" ? "=" + item[k] : ""))
            console.log("eink: ScreenModeItem: " + keys.join(", "))
        }
    }

    // After the new content has been drawn; after a scroll a moment longer, so a few quick swipes end in one request.
    // A new page or view is also where typing ends.
    function clear(reason) {
        Keyboard.hide()
        // After a scroll, nothing: on the Paper Pro scheduleGhostRemoval redraws the whole screen, which flashes the header, the search
        // and the chips on every scroll. xochitl's own lists leave a scroll to the list's own redraw too.
        if (reason === "scroll")
            return
        pending.reason = reason
        pending.interval = reason === "scroll" ? 400 : 60
        pending.restart()
    }

    property Timer pending: Timer {
        property string reason: ""
        onTriggered: {
            eink.resolve()
            if (eink.framebuffer) {
                try {
                    eink.framebuffer.scheduleGhostRemoval()
                    return
                } catch (e) {
                    if (!eink.reported) console.log("eink: scheduleGhostRemoval failed: " + e)
                    eink.reported = true
                }
            }
            if (reason === "scroll")
                return
            if (eink.ghostBuster) {
                try {
                    eink.ghostBuster.forceClearNow("vemanager")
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
