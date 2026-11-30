import QtQuick
import "../components"
import "../js/catalog.mjs" as Catalog
import "../lib/format.mjs" as Format

// The mods, scrolling. Every row is built (a few hundred at most), and the panel's ghosting is cleared once a scroll stops (Eink).
// For e-ink: no overshoot at the ends, and a flick that stops soon, so the panel redraws as little as it can.
Item {
    id: list
    property var app
    property var items: []
    property string emptyText: ""
    // "discover" shows an installed mod as Installed rather than offering its removal.
    property string context: ""
    signal opened(string name)

    readonly property real rowHeight: Theme.px(Theme.landscape ? 80 : 102)    // ModRow's height; in landscape it has one line less
    // How many rows fit at once, for the layout checks.
    readonly property int visibleRows: Math.floor(flick.height / rowHeight)
    property alias flickable: flick
    onItemsChanged: flick.contentY = 0

    Rectangle { width: parent.width; height: Theme.px(1.5); color: Theme.ink; visible: list.items.length > 0 }
    Flickable {
        id: flick
        objectName: "mod-list-flickable"
        anchors.fill: parent
        anchors.topMargin: Theme.px(1.5)
        clip: true
        contentWidth: width
        contentHeight: rows.height
        boundsBehavior: Flickable.StopAtBounds
        flickDeceleration: 8000
        maximumFlickVelocity: 5000
        pixelAligned: true
        onMovementEnded: Eink.clear("scroll")
        // The list takes the presses on it, so it ends typing itself: a scroll, or a tap on a part with no control.
        onMovementStarted: Keyboard.hide()
        TapHandler { onTapped: Keyboard.hide() }
        Column {
            id: rows
            width: flick.width
            Repeater {
                model: list.items
                delegate: ModRow {
                    width: rows.width
                    name: modelData.name
                    description: modelData.description || ""
                    meta: Format.formatCount(modelData.downloadsAll || 0) + " downloads · " + Format.relativeTime(Catalog.releasedSeconds(modelData))
                    starred: list.app.isFavorite(modelData.name)
                    action: list.app.actionFor(modelData.name, list.context)
                    onOpened: list.opened(modelData.name)
                    onStarToggled: list.app.toggleFavorite(modelData.name)
                    onActionClicked: list.app.act(modelData.name)
                }
            }
        }
    }
    Label {
        visible: list.items.length === 0 && list.emptyText !== ""
        objectName: "empty-text"
        text: list.emptyText
        size: 17; muted: true; width: parent.width
        y: Theme.px(24)
    }
}
