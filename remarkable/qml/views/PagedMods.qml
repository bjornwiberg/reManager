import QtQuick
import "../components"
import "../js/catalog.mjs" as Catalog
import "../lib/format.mjs" as Format

// The mods, scrolling; the panel's ghosting is cleared once a scroll stops (Eink).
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
    // Discover: the mods that do not suit this tablet come last, behind "› N incompatible", as on the desktop.
    property bool groupIncompatible: false
    property bool showIncompatible: false
    // Opening or closing the group keeps the scroll position: a new model would put the view back at the top.
    function toggleIncompatible() {
        var y = flick.contentY
        showIncompatible = !showIncompatible
        flick.forceLayout()
        flick.contentY = Math.max(0, Math.min(y, flick.contentHeight - flick.height))
    }
    readonly property var usable: groupIncompatible ? items.filter(function(p) { return p.compatible !== false }) : items
    readonly property var incompatible: groupIncompatible ? items.filter(function(p) { return p.compatible === false }) : []
    readonly property var entries: incompatible.length ? usable.concat([{ __toggle: true }]).concat(showIncompatible ? incompatible : []) : usable
    onItemsChanged: { showIncompatible = false; flick.positionViewAtBeginning() }

    Rectangle { width: parent.width; height: Theme.px(1.5); color: Theme.ink; visible: list.items.length > 0 }
    // Rows are created as they come on screen (a ListView), so opening a long list costs only the rows in view.
    ListView {
        id: flick
        objectName: "mod-list-flickable"
        anchors.fill: parent
        anchors.topMargin: Theme.px(1.5)
        clip: true
        model: list.visible ? list.entries : []
        cacheBuffer: Math.max(0, Math.round(height / 2))
        boundsBehavior: Flickable.StopAtBounds
        flickDeceleration: 8000
        maximumFlickVelocity: 5000
        pixelAligned: true
        onMovementEnded: Eink.clear("scroll")
        // The list takes the presses on it, so it ends typing itself: a scroll, or a tap on a part with no control.
        onMovementStarted: Keyboard.hide()
        TapHandler { onTapped: Keyboard.hide() }
        delegate: Loader {
            width: flick.width
            property var entry: modelData
            sourceComponent: modelData.__toggle ? toggleRow : modRow
        }
        Component {
            id: toggleRow
            IncompatibleToggle {
                width: parent ? parent.width : 0
                count: list.incompatible.length
                open: list.showIncompatible
                onToggled: list.toggleIncompatible()
            }
        }
        Component {
            id: modRow
            ModRow {
                readonly property var p: parent ? parent.entry : ({})
                width: parent ? parent.width : 0
                name: p.name || ""
                description: p.description || ""
                meta: Format.formatCount(p.downloadsAll || 0) + " downloads · " + Format.relativeTime(Catalog.releasedSeconds(p))
                starred: list.app.isFavorite(name)
                action: list.app.actionFor(name, list.context)
                reason: list.app.incompatibleLabel(name)
                onOpened: list.opened(name)
                onStarToggled: list.app.toggleFavorite(name)
                onActionClicked: list.app.act(name)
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
