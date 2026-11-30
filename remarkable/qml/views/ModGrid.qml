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

    readonly property int columns: width / Theme.u >= 600 ? 2 : 1
    readonly property real gap: Theme.px(14)
    onItemsChanged: positionViewAtBeginning()
    clip: true
    model: visible ? items : []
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
    delegate: Item {
        width: grid.cellWidth
        height: grid.cellHeight
        ModCard {
            // The gap between columns is split, so both columns line up with the edges.
            x: index % grid.columns === 0 ? 0 : grid.gap / 2
            width: grid.cellWidth - (grid.columns > 1 ? grid.gap / 2 : 0)
            height: grid.cellHeight - grid.gap
            readonly property var upgrade: grid.context === "upgrades" ? grid.app.upgrades[modelData.name] : null
            name: modelData.name
            category: grid.categoryOf(modelData)
            description: upgrade ? upgrade.from + " → " + upgrade.to : (modelData.description || "")
            author: modelData.upstreamAuthor || ""
            downloads: Format.formatCount(modelData[grid.dlField] || 0) + (grid.dlField === "downloads30d" ? "/mo" : "")
            age: Format.relativeTime(grid.seconds(modelData))
            starred: grid.app.isFavorite(modelData.name)
            action: grid.context === "upgrades" ? (grid.app.isStaged("upgrade", modelData.name) ? "upgrading" : "upgrade") : grid.app.actionFor(modelData.name, grid.context)
            reason: grid.app.incompatibleLabel(modelData.name)
            onOpened: grid.opened(modelData.name)
            onStarToggled: grid.app.toggleFavorite(modelData.name)
            onActionClicked: grid.context === "upgrades" ? grid.app.toggleUpgrade(modelData.name) : grid.app.act(modelData.name)
        }
    }
}
