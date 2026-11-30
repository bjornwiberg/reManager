pragma Singleton
import QtQuick

// E-ink rules (docs/port, mockups): black on white, no shadows, gradients or animations, touch targets of at least 44 px at the mockups'
// half scale (88 px on the tablet), color never carries meaning. Sizes are the mockups' (810 x 1080 for the Paper Pro); u scales them to
// the window, set by Main.qml from its width and height, and never below 88 / touch so touch targets keep their size on smaller screens.
// landscape is set when the window is too short for the mockups' stacked layout and wide enough to put more on each line, which views
// then do.
QtObject {
    property real u: 2.0
    property bool landscape: false

    readonly property color ink: "#111111"
    readonly property color body: "#222222"
    readonly property color muted: "#3d3d3d"
    readonly property color rule: "#8f8f8f"
    readonly property color paper: "#ffffff"

    readonly property real touch: 52
    readonly property real gutter: 40

    function px(n) { return Math.round(n * u) }
}
