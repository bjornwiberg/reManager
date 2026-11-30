import QtQuick
import "../components"
import "../js/catalog.mjs" as Catalog
import "../lib/format.mjs" as Format

// A page of mods sized to the space, with a pager: e-ink redraws a page at a time instead of scrolling.
Item {
    id: list
    property var app
    property var items: []
    property int page: 0
    property string emptyText: ""
    signal opened(string name)

    readonly property real rowHeight: Theme.px(Theme.landscape ? 80 : 102)    // ModRow's height; in landscape it has one line less
    // Rows above the pager (a touch target and a gap).
    readonly property int perPage: Math.max(1, Math.floor((height - Theme.px(Theme.touch + 12)) / rowHeight))
    readonly property var current: Catalog.page(items, page, perPage)
    onItemsChanged: page = 0

    Rectangle { width: parent.width; height: Theme.px(1.5); color: Theme.ink; visible: list.items.length > 0 }
    Column {
        id: rows
        width: parent.width
        y: Theme.px(1.5)
        Repeater {
            model: list.current.items
            delegate: ModRow {
                width: rows.width
                name: modelData.name
                description: modelData.description || ""
                meta: Format.formatCount(modelData.downloadsAll || 0) + " downloads · " + Format.relativeTime(Catalog.releasedSeconds(modelData))
                starred: list.app.isFavorite(modelData.name)
                action: list.app.actionFor(modelData.name)
                onOpened: list.opened(modelData.name)
                onStarToggled: list.app.toggleFavorite(modelData.name)
                onActionClicked: list.app.act(modelData.name)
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
    Pager {
        anchors.bottom: parent.bottom
        anchors.horizontalCenter: parent.horizontalCenter
        page: list.current.page
        pages: list.current.pages
        onMoved: function(p) { list.page = p }
    }
}
