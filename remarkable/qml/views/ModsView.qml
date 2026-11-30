import QtQuick
import "../components"
import "../js/catalog.mjs" as Catalog
import "../lib/search.mjs" as Search

// Mods: search, then Discover (Overview, All, Starred, a category), Installed or Upgrades.
Item {
    id: view
    property var app
    property string tab: "discover"
    onTabChanged: Eink.clear("tab")
    property string mode: "overview"     // overview | all | starred | category
    property string category: ""
    property string sort: "popular"
    property bool sortOpen: false
    signal opened(string name)

    readonly property string query: search.text
    readonly property var cats: Catalog.categories(app.packages)
    // How many categories get a chip of their own; the rest are behind More, as in the mockups. Fewer on a narrow screen, so the chips
    // keep to two lines and the list keeps its rows; in landscape, as many as fit on one line beside Sort.
    readonly property int chipCategories: Theme.landscape ? Math.max(0, Math.min(5, Math.floor((chips.width / Theme.u - 470) / 115)))
                                                      : width / Theme.u >= 680 ? 5 : 2
    property bool moreOpen: false

    // Search, then the tabs under it; in landscape, the tabs and then search on one line.
    Item {
        id: top
        width: parent.width
        height: Theme.landscape ? Math.max(searchRow.height, tabs.height) : searchRow.height + Theme.px(18) + tabs.height
        Row {
            id: searchRow
            x: Theme.landscape ? tabs.width + Theme.px(32) : 0
            width: parent.width - x
            spacing: Theme.px(12)
            SearchField { id: search; width: parent.width - refresh.width - parent.spacing }
            IconButton {
                id: refresh
                objectName: "refresh-catalog"
                icon: "refresh"; name: "Refresh catalog"; side: 56
                enabled: !view.app.catalogLoading
                onClicked: view.app.refreshCatalog()
            }
        }
        Tabs {
            id: tabs
            y: Theme.landscape ? 0 : searchRow.height + Theme.px(18)
            width: Theme.landscape ? implicitWidth : parent.width
            current: view.tab
            options: [
                { key: "discover", label: "Discover" },
                { key: "installed", label: "Installed", count: view.app.installedCount },
                { key: "upgrades", label: "Upgrades", count: view.app.upgradeCount }
            ]
            onPicked: function(key) { view.tab = key; search.text = "" }
        }
    }

    Item {
        id: body
        anchors.top: top.bottom; anchors.topMargin: Theme.px(Theme.landscape ? 12 : 18)
        anchors.left: parent.left; anchors.right: parent.right; anchors.bottom: parent.bottom

        // Discover.
        Item {
            anchors.fill: parent
            visible: view.tab === "discover"
            Flow {
                id: chips
                width: sortRow.visible && Theme.landscape ? parent.width - sortRow.width - Theme.px(12) : parent.width
                spacing: Theme.px(10)
                visible: view.query === ""
                Chip { objectName: "chip-overview"; text: "Overview"; chosen: view.mode === "overview"; onClicked: view.mode = "overview" }
                Chip { objectName: "chip-all"; text: "All"; count: Catalog.listed(view.app.packages).length; chosen: view.mode === "all"; onClicked: view.mode = "all" }
                Chip { objectName: "chip-starred"; text: "Starred"; count: view.app.favorites.length; chosen: view.mode === "starred"; onClicked: view.mode = "starred" }
                Repeater {
                    model: view.moreOpen ? view.cats : view.cats.slice(0, view.chipCategories)
                    delegate: Chip {
                        objectName: "chip-" + modelData.slug
                        text: modelData.label; count: modelData.count
                        chosen: view.mode === "category" && view.category === modelData.slug
                        onClicked: { view.mode = "category"; view.category = modelData.slug; view.moreOpen = false }
                    }
                }
                Chip {
                    objectName: "chip-more"
                    visible: view.cats.length > view.chipCategories
                    text: view.moreOpen ? "Less" : "More"
                    menu: !view.moreOpen
                    onClicked: view.moreOpen = !view.moreOpen
                }
            }
            Row {
                id: sortRow
                anchors.top: chips.visible && !Theme.landscape ? chips.bottom : parent.top
                anchors.topMargin: chips.visible && !Theme.landscape ? Theme.px(14) : 0
                x: Theme.landscape ? parent.width - width : 0     // not an anchor: clearing one leaves the item where it was
                visible: view.query === "" && view.mode !== "overview"
                spacing: Theme.px(12)
                Button {
                    objectName: "sort-button"
                    text: "Sort: " + Search.SORT_LABELS[view.sort]
                    icon: "down"
                    onClicked: view.sortOpen = !view.sortOpen
                }
            }
            Flow {
                id: sortMenu
                visible: view.sortOpen
                z: 5
                anchors.top: sortRow.bottom; anchors.topMargin: Theme.px(8)
                width: parent.width
                spacing: Theme.px(8)
                Repeater {
                    model: ["popular", "downloads", "added", "recent", "name"]
                    delegate: Chip {
                        objectName: "sort-" + modelData
                        text: Search.SORT_LABELS[modelData]; chosen: view.sort === modelData
                        onClicked: { view.sort = modelData; view.sortOpen = false }
                    }
                }
            }
            // Overview: Popular, New, Updated.
            Column {
                id: overview
                visible: view.query === "" && view.mode === "overview"
                anchors.top: chips.bottom; anchors.topMargin: Theme.px(18)
                width: parent.width
                spacing: Theme.px(14)
                Repeater {
                    // As many rows per section as fit, three sections with a heading each.
                    model: Catalog.overview(view.app.packages, Math.max(1, Math.floor((body.height - chips.height - Theme.px(3 * 40 + 18)) / (3 * Theme.px(96)))))
                    delegate: Column {
                        width: overview.width
                        spacing: Theme.px(6)
                        Label { text: modelData.title.toUpperCase(); size: 16; bold: true; font.letterSpacing: Theme.px(1.4) }
                        Repeater {
                            model: modelData.items
                            delegate: ModRow {
                                width: overview.width
                                name: modelData.name
                                description: modelData.description || ""
                                starred: view.app.isFavorite(modelData.name)
                                action: view.app.actionFor(modelData.name)
                                onOpened: view.opened(modelData.name)
                                onStarToggled: view.app.toggleFavorite(modelData.name)
                                onActionClicked: view.app.act(modelData.name)
                            }
                        }
                    }
                }
            }
            PagedMods {
                objectName: "discover-list"
                visible: view.query !== "" || view.mode !== "overview"
                anchors.top: sortRow.visible && !(Theme.landscape && chips.visible && chips.height >= sortRow.height) ? sortRow.bottom : (chips.visible ? chips.bottom : parent.top)
                anchors.topMargin: Theme.px(Theme.landscape ? 8 : 14)
                anchors.left: parent.left; anchors.right: parent.right; anchors.bottom: parent.bottom
                app: view.app
                items: Catalog.select(view.app.packages, {
                    query: view.query,
                    category: view.mode === "category" ? view.category : "",
                    starred: view.mode === "starred" && view.query === "" ? view.app.favorites : null,
                    sort: view.sort
                })
                emptyText: view.query !== "" ? "No mods match “" + view.query + "”."
                         : view.mode === "starred" ? "Tap the star on any mod to keep it here, installed or not. Stars are saved on the tablet and stay after the app is closed."
                         : view.app.catalogLoading ? "Loading the catalog…" : "No mods here."
                onOpened: function(name) { view.opened(name) }
            }
        }

        // Installed.
        PagedMods {
            objectName: "installed-list"
            anchors.fill: parent
            visible: view.tab === "installed"
            app: view.app
            items: Object.keys(view.app.installed).sort().map(function(name) {
                var pkg = view.app.packageNamed(name)
                return pkg ? pkg : { name: name, description: "Installed, not in the catalog", downloadsAll: 0, version: view.app.installed[name] }
            }).filter(function(p) { return view.query === "" || p.name.indexOf(view.query.toLowerCase()) >= 0 })
            emptyText: "No mods are installed."
            onOpened: function(name) { view.opened(name) }
        }

        // Upgrades.
        Item {
            anchors.fill: parent
            visible: view.tab === "upgrades"
            Column {
                width: parent.width
                spacing: Theme.px(20)
                Row {
                    width: parent.width
                    visible: view.app.upgradeCount > 0
                    Label { text: view.app.upgradeCount + (view.app.upgradeCount === 1 ? " upgrade available" : " upgrades available"); size: 16; bold: true; width: parent.width - upgradeAll.width; anchors.verticalCenter: parent.verticalCenter }
                    Button { id: upgradeAll; objectName: "upgrade-all"; text: "Upgrade all"; primary: true; minHeight: 56; textSize: 18; onClicked: view.app.upgradeAll() }
                }
                Label { visible: view.app.upgradeCount === 0; objectName: "no-upgrades"; text: "Everything is up to date."; size: 17; muted: true }
                Column {
                    width: parent.width
                    Repeater {
                        model: Object.keys(view.app.upgrades).sort()
                        delegate: Item {
                            objectName: "upgrade-" + modelData
                            width: parent.width
                            height: Theme.px(92)
                            Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: Theme.px(1); color: Theme.rule }
                            Column {
                                anchors.verticalCenter: parent.verticalCenter
                                spacing: Theme.px(6)
                                Label { text: modelData; size: 20; bold: true }
                                Label { text: view.app.upgrades[modelData].from + " → " + view.app.upgrades[modelData].to; size: 16; muted: true }
                            }
                            MouseArea { anchors.fill: parent; onClicked: view.opened(modelData) }
                            Button {
                                objectName: "upgrade-button-" + modelData
                                anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter
                                text: view.app.isStaged("upgrade", modelData) ? "Upgrading" : "Upgrade"
                                icon: view.app.isStaged("upgrade", modelData) ? "check" : ""
                                emphasized: true
                                onClicked: view.app.toggleUpgrade(modelData)
                            }
                        }
                    }
                }
                Label { text: "Upgrade and Upgrade all add to the same list of changes as installs and removals."; size: 15; muted: true; width: parent.width }
            }
        }
    }
}
