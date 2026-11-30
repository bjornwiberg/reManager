import QtQuick
import "../components"
import "../js/catalog.mjs" as Catalog
import "../lib/format.mjs" as Format

// Mods as cards (the desktop's grid view), for Discover, Installed and Upgrades alike. Cards are created as they come on screen
// (GridView), so opening a long list costs only what is in view; the panel's ghosting is cleared once a scroll stops.
GridView {
    id: grid
    property var app
    property var items: []
    // "discover" (an installed mod shows Installed), "installed" (its action removes), "upgrades" (its action stages the upgrade).
    property string context: ""
    property string emptyText: ""
    // Which downloads and date the footer shows (Search.statsForSort), and the category the list is about, if any.
    property string dlField: "downloadsAll"
    property string timeField: "released"
    property string activeCategory: ""
    signal opened(string name)

    // As many columns as cards of at least minCardWidth fit, up to three: two on a Paper Pro upright, three in landscape, one on a Move.
    readonly property real minCardWidth: 290
    readonly property int columns: Math.max(1, Math.min(3, Math.floor(width / Theme.u / minCardWidth)))
    readonly property real gap: Theme.px(14)
    // Cards are equally wide with a gap between them; a card's place in its cell follows from its column.
    readonly property real cardWidth: (width - gap * (columns - 1)) / columns
    function cardX(index) { var col = index % columns; return col * (cardWidth + gap) - col * cellWidth }
    // Discover: the mods that do not suit this tablet come last, behind "› N incompatible", as on the desktop. The toggle takes a
    // whole row: empty cells fill the last row before it, and it spans the empty cells after it.
    property bool groupIncompatible: false
    property bool showIncompatible: false
    // Opening or closing the group keeps the scroll position: a new model would put the view back at the top.
    function toggleIncompatible() {
        var y = grid.contentY
        showIncompatible = !showIncompatible
        grid.forceLayout()
        grid.contentY = Math.max(0, Math.min(y, grid.contentHeight - grid.height))
    }
    readonly property var usable: groupIncompatible ? items.filter(function(p) { return p.compatible !== false }) : items
    readonly property var incompatible: groupIncompatible ? items.filter(function(p) { return p.compatible === false }) : []
    readonly property var entries: {
        if (!incompatible.length) return usable
        var out = usable.slice()
        while (out.length % columns) out.push({ __spacer: true })
        out.push({ __toggle: true })
        for (var i = 1; i < columns; i++) out.push({ __spacer: true })
        return showIncompatible ? out.concat(incompatible) : out
    }
    onItemsChanged: { showIncompatible = false; positionViewAtBeginning() }
    clip: true
    model: visible ? entries : []
    cellWidth: Math.floor(width / columns)
    cellHeight: Theme.px(Theme.landscape ? 176 : 206) + gap
    cacheBuffer: Math.max(0, Math.round(height / 2))
    boundsBehavior: Flickable.StopAtBounds; flickDeceleration: 8000; maximumFlickVelocity: 5000; pixelAligned: true
    onMovementStarted: Keyboard.hide()
    onMovementEnded: Eink.clear("scroll")

    function categoryOf(p) {
        if (activeCategory !== "" && (p.categories || []).indexOf(activeCategory) >= 0) return Catalog.categoryLabel(activeCategory)
        return (p.categories || []).length ? Catalog.categoryLabel(p.categories[0]) : ""
    }
    function seconds(p) { return timeField === "firstReleased" ? (p.firstReleased ? Date.parse(p.firstReleased) / 1000 : 0) : Catalog.releasedSeconds(p) }

    Label {
        visible: grid.items.length === 0 && grid.emptyText !== ""
        objectName: "empty-text"
        text: grid.emptyText
        size: 17; muted: true; width: parent.width; y: Theme.px(24)
    }
    delegate: Loader {
        width: grid.cellWidth
        height: grid.cellHeight
        property var entry: modelData
        property int entryIndex: index
        sourceComponent: modelData.__toggle ? toggleCell : modelData.__spacer ? null : cardCell
    }
    Component {
        id: toggleCell
        Item {
            IncompatibleToggle {
                width: grid.width
                anchors.verticalCenter: parent.verticalCenter
                count: grid.incompatible.length
                open: grid.showIncompatible
                onToggled: grid.toggleIncompatible()
            }
        }
    }
    Component {
        id: cardCell
        Item {
            readonly property var p: parent ? parent.entry : ({})
            readonly property int i: parent ? parent.entryIndex : 0
            ModCard {
                x: grid.cardX(parent.i)
                width: grid.cardWidth
                height: grid.cellHeight - grid.gap
                readonly property var upgrade: grid.context === "upgrades" ? grid.app.upgrades[parent.p.name] : null
                name: parent.p.name || ""
                category: grid.categoryOf(parent.p)
                description: upgrade ? upgrade.from + " → " + upgrade.to : (parent.p.description || "")
                author: parent.p.upstreamAuthor || ""
                downloads: Format.formatCount(parent.p[grid.dlField] || 0) + (grid.dlField === "downloads30d" ? "/mo" : "")
                age: Format.relativeTime(grid.seconds(parent.p))
                starred: grid.app.isFavorite(name)
                action: grid.context === "upgrades" ? (grid.app.isStaged("upgrade", name) ? "upgrading" : "upgrade") : grid.app.actionFor(name, grid.context)
                reason: grid.app.incompatibleLabel(name)
                onOpened: grid.opened(name)
                onStarToggled: grid.app.toggleFavorite(name)
                onActionClicked: grid.context === "upgrades" ? grid.app.toggleUpgrade(name) : grid.app.act(name)
            }
        }
    }
}
