pragma Singleton
import QtQuick

// The on-screen keyboard. Typing in the search field brings up the tablet's keyboard, which covers the bottom of the screen (where
// Apply is) and has no key of its own to close it, so the app closes it: it takes the focus away from the field (Main.qml's root
// takes it), asks Qt's input method to hide, and closes AppLoad's own keyboard if that is the one showing.
QtObject {
    // Main.qml's root: it takes the focus, and its parents lead to AppLoad's window.
    property Item root: null

    function hide() {
        if (root)
            root.forceActiveFocus()
        Qt.inputMethod.hide()
        // AppLoad's window has virtualKeyboardRef (resources/qml/window.qml); there is no such parent in the tests.
        for (var p = root ? root.parent : null; p; p = p.parent) {
            if (p.virtualKeyboardRef !== undefined) {
                if (p.virtualKeyboardRef && p.virtualKeyboardRef.active)
                    p.virtualKeyboardRef.active = false
                break
            }
        }
    }
}
