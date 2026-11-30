import QtQuick
import "../components"
import "../js/catalog.mjs" as Catalog
import "../lib/search.mjs" as Search
import "../lib/format.mjs" as Format
import "../lib/followFeed.mjs" as FollowFeed

// Mods: search, then Discover (Overview, All, Starred, a category), Installed or Upgrades.
Item {
    id: view
    property var app
    property string tab: "discover"
    onTabChanged: Eink.clear("tab")
    property string mode: "overview"     // overview | all | starred | category
    property string category: ""
    property string sort: "popular"
    // Cards or rows, as the desktop's toggle; cards first, as there. Kept while the app runs.
    property string viewMode: "grid"
    // A developer's mods ("Mods by X"), or "all" for All developers, or "".
    property string devView: ""
    // Where Back goes: [{label, mode, category, devView}], as the desktop's returnStack.
    property var returnStack: []
    signal opened(string name)

    readonly property string query: search.text
    readonly property var cats: Catalog.categories(app.packages)
    // How many categories get a chip of their own; the rest are in More's menu. Fewer on a narrow screen, so the chips keep to two
    // lines; in landscape, as many as fit on one line.
    readonly property int chipCategories: Theme.landscape ? Math.max(0, Math.min(6, Math.floor((width / Theme.u - 470) / 115)))
                                                      : width / Theme.u >= 680 ? 5 : 2
    readonly property var hiddenCats: cats.slice(chipCategories)
    readonly property bool hiddenSelected: mode === "category" && hiddenCats.some(function(c) { return c.slug === view.category })

    // What a filtered view lists (DiscoverView.tsx: sortedPackages, devPackages).
    readonly property var items: devView !== "" && devView !== "all"
        ? app.packages.filter(function(p) { return p.upstreamAuthor === view.devView })
              .sort(function(a, b) { return (b.compatible === a.compatible ? 0 : b.compatible ? 1 : -1) || (b.downloadsAll || 0) - (a.downloadsAll || 0) })
        : Catalog.select(app.packages, {
              query: query,
              category: mode === "category" ? category : "",
              starred: mode === "starred" && query === "" ? app.favorites : null,
              sort: sort
          })
    readonly property string title: devView === "all" ? "All developers"
        : devView !== "" ? "Mods by " + devView
        : query !== "" ? items.length + (items.length === 1 ? " result" : " results")
        : mode === "all" ? "All mods" : mode === "starred" ? "Starred" : Catalog.categoryLabel(category)
    readonly property var stats: Search.statsForSort(sort)
    // A filtered list rather than the Overview. Not the heading's visible, which is false whenever this view is hidden.
    readonly property bool filtered: query !== "" || mode !== "overview" || devView !== ""

    // Overview (DiscoverView.tsx): the follow feed, popular this month and recently added among mods to discover, and the developers.
    readonly property var installedMap: new Map(Object.keys(app.installed).map(function(n) { return [n, app.installed[n]] }))
    readonly property var userFacing: app.packages.filter(function(p) {
        return p.compatible && !p.isFramework && p.status !== "unmaintained" && p.status !== "deprecated" && app.installed[p.name] === undefined
    })
    readonly property var popular: userFacing.slice().sort(function(a, b) { return (b.downloads30d || 0) - (a.downloads30d || 0) }).slice(0, 8)
    readonly property var recentlyAdded: userFacing.slice().sort(function(a, b) { return (b.firstReleased || "").localeCompare(a.firstReleased || "") }).slice(0, 8)
    readonly property var feed: FollowFeed.followFeedPackages(app.packages.filter(function(p) { return !p.hidden }), app.follows, installedMap, false)
    readonly property var developers: {
        var map = {}
        app.packages.forEach(function(p) {
            var d = p.upstreamAuthor || "unknown"
            if (!map[d]) map[d] = { name: d, pkgs: 0, dl: 0, latest: "" }
            map[d].pkgs++
            map[d].dl += p.downloadsAll || 0
            if ((p.firstReleased || "") > map[d].latest) map[d].latest = p.firstReleased || ""
        })
        return Object.keys(map).map(function(k) { return map[k] }).sort(function(a, b) { return b.dl - a.dl || b.pkgs - a.pkgs })
    }

    function select(newMode, newCategory) {
        returnStack = []
        devView = ""
        mode = newMode
        category = newCategory || ""
    }
    function navigateTo(opts) {
        returnStack = returnStack.concat([{ label: mode === "overview" && devView === "" ? "Overview" : title, mode: mode, category: category, devView: devView }])
        devView = opts.devView || ""
        if (opts.mode) mode = opts.mode
        if (opts.sort) sort = opts.sort
    }
    function back() {
        var target = returnStack[returnStack.length - 1]
        if (!target) return
        returnStack = returnStack.slice(0, -1)
        mode = target.mode; category = target.category; devView = target.devView
    }
    function seconds(iso) { return iso ? Date.parse(iso) / 1000 : 0 }
    function downloadsText(p, field) { return Format.formatCount(p[field] || 0) + (field === "downloads30d" ? "/mo" : "") }
    function ageText(p, field) { return Format.relativeTime(field === "firstReleased" ? seconds(p.firstReleased) : Catalog.releasedSeconds(p)) }
    function cardCategory(p) {
        if (mode === "category" && (p.categories || []).indexOf(category) >= 0) return Catalog.categoryLabel(category)
        return (p.categories || []).length ? Catalog.categoryLabel(p.categories[0]) : ""
    }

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
                { key: "discover", label: "Discover", count: view.feed.length > 0 ? view.feed.length : undefined },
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

        // Discover (the desktop's DiscoverView): chips, then the Overview, or a heading over a filtered list, cards or rows.
        Item {
            id: discover
            anchors.fill: parent
            visible: view.tab === "discover"
            Flow {
                id: chips
                width: parent.width
                spacing: Theme.px(10)
                visible: view.query === ""
                Chip { objectName: "chip-overview"; text: "Overview"; chosen: view.mode === "overview" && view.devView === ""; onClicked: view.select("overview") }
                Chip { objectName: "chip-all"; text: "All"; count: Catalog.listed(view.app.packages).length; chosen: view.mode === "all" && view.devView === ""; onClicked: view.select("all") }
                Chip { objectName: "chip-starred"; text: "Starred"; count: view.app.favorites.length; chosen: view.mode === "starred" && view.devView === ""; onClicked: view.select("starred") }
                Repeater {
                    model: view.cats.slice(0, view.chipCategories)
                    delegate: Chip {
                        objectName: "chip-" + modelData.slug
                        text: modelData.label; count: modelData.count
                        chosen: view.mode === "category" && view.category === modelData.slug && view.devView === ""
                        onClicked: view.select("category", modelData.slug)
                    }
                }
                Chip {
                    id: moreChip
                    objectName: "chip-more"
                    visible: view.hiddenCats.length > 0
                    text: "More"; menu: true
                    // Highlighted while one of its categories is shown, as on the desktop.
                    chosen: view.hiddenSelected && view.devView === ""
                    onClicked: moreMenu.show(moreChip)
                }
            }

            // Back to where a See all or a developer came from; the title; Follow for a developer, or the sort and the view toggle.
            Item {
                id: heading
                visible: view.filtered
                anchors.top: chips.visible ? chips.bottom : parent.top; anchors.topMargin: chips.visible ? Theme.px(14) : 0
                width: parent.width
                height: view.filtered ? backLink.height + headingRow.height : 0
                Item {
                    id: backLink
                    objectName: "discover-back"
                    visible: view.returnStack.length > 0
                    width: backRow.width; height: visible ? Theme.px(Theme.touch) : 0
                    Row {
                        id: backRow
                        spacing: Theme.px(6)
                        anchors.verticalCenter: parent.verticalCenter
                        Icon { name: "back"; size: 18; color: Theme.muted; anchors.verticalCenter: parent.verticalCenter }
                        Label { text: view.returnStack.length ? view.returnStack[view.returnStack.length - 1].label : ""; size: 16; muted: true }
                    }
                    MouseArea { anchors.fill: parent; onClicked: view.back() }
                }
                Item {
                    id: headingRow
                    anchors.top: backLink.bottom
                    width: parent.width; height: Theme.px(56)
                    Label {
                        objectName: "discover-title"
                        text: view.title.toUpperCase(); size: 16; bold: true; font.letterSpacing: Theme.px(1.4)
                        anchors.verticalCenter: parent.verticalCenter
                        width: parent.width - controls.width - Theme.px(12); elide: Text.ElideRight; wrapMode: Text.NoWrap
                    }
                    Row {
                        id: controls
                        anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter
                        spacing: Theme.px(10)
                        Button {
                            objectName: "follow-developer"
                            visible: view.devView !== "" && view.devView !== "all"
                            text: view.app.isFollowing(view.devView) ? "Following" : "Follow"
                            primary: view.app.isFollowing(view.devView)
                            onClicked: view.app.toggleFollow(view.devView)
                        }
                        Button {
                            id: sortButton
                            objectName: "sort-button"
                            visible: view.devView === "" && view.query === ""
                            text: Search.SORT_LABELS[view.sort]; icon: "down"
                            onClicked: sortMenu.show(sortButton)
                        }
                        IconButton {
                            objectName: "view-toggle"
                            visible: view.devView !== "all"
                            icon: view.viewMode === "grid" ? "list" : "grid"
                            name: view.viewMode === "grid" ? "Switch to list view" : "Switch to card view"
                            onClicked: view.viewMode = view.viewMode === "grid" ? "list" : "grid"
                        }
                    }
                }
            }

            // The three ways to show a filtered list stay; the one not shown has no model, so it costs nothing (switching a Loader made
            // the old view build rows for the new list while it was being thrown away).
            Item {
                id: listing
                visible: view.filtered
                anchors.top: heading.bottom; anchors.topMargin: Theme.px(8)
                anchors.left: parent.left; anchors.right: parent.right; anchors.bottom: parent.bottom
                readonly property string shown: !view.filtered ? "" : view.devView === "all" ? "developers" : view.viewMode === "grid" ? "cards" : "rows"
                PagedMods {
                    anchors.fill: parent
                    visible: listing.shown === "rows"
                    objectName: visible ? "discover-list" : ""
                    app: view.app
                    context: "discover"
                    groupIncompatible: true
                    items: view.items
                    emptyText: view.query !== "" ? "No mods match “" + view.query + "”."
                             : view.mode === "starred" ? "Tap the star on any mod to keep it here, installed or not. Stars are saved on the tablet and stay after the app is closed."
                             : view.app.catalogLoading ? "Loading the catalog…" : "No mods here."
                    onOpened: function(name) { view.opened(name) }
                }
                ModGrid {
                    anchors.fill: parent
                    visible: listing.shown === "cards"
                    objectName: visible ? "discover-list" : ""
                    app: view.app
                    context: "discover"
                    groupIncompatible: true
                    items: view.items
                    dlField: view.stats.dlField
                    timeField: view.stats.timeField
                    activeCategory: view.mode === "category" ? view.category : ""
                    emptyText: view.mode === "starred" ? "Tap the star on any mod to keep it here, installed or not. Stars are saved on the tablet and stay after the app is closed." : "No mods here."
                    onOpened: function(name) { view.opened(name) }
                }
                // Developers are created as they come on screen too.
                GridView {
                    id: devGrid
                    anchors.fill: parent
                    visible: listing.shown === "developers"
                    objectName: "developer-list"
                    // As the card grid: columns of at least 290, up to three.
                    readonly property int columns: Math.max(1, Math.min(3, Math.floor(width / Theme.u / 290)))
                    readonly property real gap: Theme.px(14)
                    clip: true
                    model: visible ? view.developers : []
                    cellWidth: Math.floor(width / columns)
                    cellHeight: Theme.px(128) + gap
                    cacheBuffer: Math.max(0, Math.round(height / 2))
                    boundsBehavior: Flickable.StopAtBounds; flickDeceleration: 8000; maximumFlickVelocity: 5000; pixelAligned: true
                    onMovementEnded: Eink.clear("scroll")
                    delegate: Item {
                        width: devGrid.cellWidth
                        height: devGrid.cellHeight
                        DeveloperCard {
                            wide: true
                            readonly property real cardWidth: (devGrid.width - devGrid.gap * (devGrid.columns - 1)) / devGrid.columns
                            x: (index % devGrid.columns) * (cardWidth + devGrid.gap) - (index % devGrid.columns) * devGrid.cellWidth
                            width: cardWidth
                            height: devGrid.cellHeight - devGrid.gap
                            name: modelData.name; mods: modelData.pkgs; downloads: Format.formatCount(modelData.dl)
                            following: view.app.isFollowing(modelData.name)
                            onOpened: view.navigateTo({ devView: modelData.name })
                            onFollowToggled: view.app.toggleFollow(modelData.name)
                        }
                    }
                }
            }

            // Overview: rows that scroll sideways, each with See all.
            Flickable {
                id: overview
                objectName: "discover-overview"
                visible: !view.filtered
                anchors.top: chips.bottom; anchors.topMargin: Theme.px(18)
                anchors.left: parent.left; anchors.right: parent.right; anchors.bottom: parent.bottom
                clip: true
                contentWidth: width; contentHeight: sections.height + Theme.px(12)
                boundsBehavior: Flickable.StopAtBounds; flickDeceleration: 8000; maximumFlickVelocity: 5000; pixelAligned: true
                onMovementStarted: Keyboard.hide()
                onMovementEnded: Eink.clear("scroll")
                Column {
                    id: sections
                    width: overview.width
                    spacing: Theme.px(26)
                    Repeater {
                        model: [
                            { key: "feed", title: "From developers you follow", items: view.feed, dl: "downloadsAll", time: "firstReleased", seeAll: { devView: "all" } },
                            { key: "popular", title: "Popular this month", items: view.popular, dl: "downloads30d", time: "released", seeAll: { mode: "all", sort: "popular" } },
                            { key: "recent", title: "Recently added", items: view.recentlyAdded, dl: "downloadsAll", time: "firstReleased", seeAll: { mode: "all", sort: "added" } }
                        ]
                        delegate: Column {
                            objectName: "section-" + modelData.key
                            visible: modelData.items.length > 0
                            width: sections.width
                            spacing: Theme.px(10)
                            property var section: modelData
                            Item {
                                width: parent.width; height: Theme.px(Theme.touch)
                                Label { text: section.title.toUpperCase(); size: 16; bold: true; font.letterSpacing: Theme.px(1.4); anchors.verticalCenter: parent.verticalCenter }
                                Label {
                                    objectName: "see-all-" + section.key
                                    text: "See all"; size: 16; muted: true
                                    anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter
                                    MouseArea { anchors.fill: parent; anchors.margins: -Theme.px(14); onClicked: view.navigateTo(section.seeAll) }
                                }
                            }
                            Flickable {
                                width: parent.width; height: Theme.px(206)
                                clip: true
                                flickableDirection: Flickable.HorizontalFlick
                                contentWidth: cardRow.width; contentHeight: height
                                boundsBehavior: Flickable.StopAtBounds; flickDeceleration: 8000; maximumFlickVelocity: 5000; pixelAligned: true
                                onMovementEnded: Eink.clear("scroll")
                                Row {
                                    id: cardRow
                                    spacing: Theme.px(14)
                                    Repeater {
                                        model: section.items
                                        delegate: ModCard {
                                            width: Theme.px(330); height: Theme.px(206)
                                            name: modelData.name
                                            category: (modelData.categories || []).length ? Catalog.categoryLabel(modelData.categories[0]) : ""
                                            description: modelData.description || ""
                                            author: modelData.upstreamAuthor || ""
                                            downloads: view.downloadsText(modelData, section.dl)
                                            age: view.ageText(modelData, section.time)
                                            starred: view.app.isFavorite(modelData.name)
                                            action: view.app.actionFor(modelData.name, "discover")
                                            onOpened: view.opened(modelData.name)
                                            onStarToggled: { if (section.key === "feed") view.app.markSeen(modelData.name); view.app.toggleFavorite(modelData.name) }
                                            onActionClicked: { if (section.key === "feed") view.app.markSeen(modelData.name); view.app.act(modelData.name) }
                                        }
                                    }
                                }
                            }
                        }
                    }
                    // Developers, when nobody followed has anything new (as on the desktop).
                    Column {
                        objectName: "section-developers"
                        visible: view.feed.length === 0 && view.developers.length > 0
                        width: sections.width
                        spacing: Theme.px(10)
                        Item {
                            width: parent.width; height: Theme.px(Theme.touch)
                            Label { text: "DEVELOPERS"; size: 16; bold: true; font.letterSpacing: Theme.px(1.4); anchors.verticalCenter: parent.verticalCenter }
                            Label {
                                objectName: "see-all-developers"
                                text: "See all"; size: 16; muted: true
                                anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter
                                MouseArea { anchors.fill: parent; anchors.margins: -Theme.px(14); onClicked: view.navigateTo({ devView: "all" }) }
                            }
                        }
                        Flickable {
                            width: parent.width; height: Theme.px(168)
                            clip: true
                            flickableDirection: Flickable.HorizontalFlick
                            contentWidth: devRow.width; contentHeight: height
                            boundsBehavior: Flickable.StopAtBounds; flickDeceleration: 8000; maximumFlickVelocity: 5000; pixelAligned: true
                            onMovementEnded: Eink.clear("scroll")
                            Row {
                                id: devRow
                                spacing: Theme.px(14)
                                Repeater {
                                    model: (view.app.follows.length > 0 ? view.developers.slice().sort(function(a, b) { return b.latest.localeCompare(a.latest) }) : view.developers).slice(0, 8)
                                    delegate: DeveloperCard {
                                        width: Theme.px(230); height: Theme.px(168)
                                        name: modelData.name; mods: modelData.pkgs; downloads: Format.formatCount(modelData.dl)
                                        following: view.app.isFollowing(modelData.name)
                                        onOpened: view.navigateTo({ devView: modelData.name })
                                        onFollowToggled: view.app.toggleFollow(modelData.name)
                                    }
                                }
                            }
                        }
                    }
                }
            }

            Menu {
                id: sortMenu
                objectName: "sort-menu"
                alignRight: true
                groups: Search.SORT_GROUPS.map(function(g) { return g.map(function(k) { return { key: k, label: Search.SORT_LABELS[k] } }) })
                current: view.sort
                onPicked: function(key) { view.sort = key }
            }
            Menu {
                id: moreMenu
                objectName: "more-menu"
                groups: [view.hiddenCats.map(function(c) { return { key: c.slug, label: c.label, count: c.count } })]
                current: view.mode === "category" ? view.category : ""
                onPicked: function(key) { view.select("category", key) }
            }
        }

        // Installed and Upgrades: a heading with the cards/rows toggle (the same choice as Discover's), then cards or rows.
        Item {
            id: installedTab
            anchors.fill: parent
            visible: view.tab === "installed"
            readonly property var items: Object.keys(view.app.installed).sort().map(function(name) {
                var pkg = view.app.packageNamed(name)
                return pkg ? pkg : { name: name, description: "Installed, not in the catalog", downloadsAll: 0, version: view.app.installed[name] }
            }).filter(function(p) { return view.query === "" || p.name.indexOf(view.query.toLowerCase()) >= 0 })
            Item {
                id: installedHeading
                width: parent.width; height: Theme.px(56)
                Label { text: installedTab.items.length + (installedTab.items.length === 1 ? " MOD INSTALLED" : " MODS INSTALLED"); size: 16; bold: true; font.letterSpacing: Theme.px(1.4); anchors.verticalCenter: parent.verticalCenter }
                IconButton {
                    objectName: "installed-view-toggle"
                    anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter
                    icon: view.viewMode === "grid" ? "list" : "grid"
                    name: view.viewMode === "grid" ? "Switch to list view" : "Switch to card view"
                    onClicked: view.viewMode = view.viewMode === "grid" ? "list" : "grid"
                }
            }
            PagedMods {
                anchors.top: installedHeading.bottom; anchors.topMargin: Theme.px(8)
                anchors.left: parent.left; anchors.right: parent.right; anchors.bottom: parent.bottom
                visible: view.viewMode === "list"
                objectName: visible ? "installed-list" : ""
                app: view.app
                items: installedTab.items
                emptyText: "No mods are installed."
                onOpened: function(name) { view.opened(name) }
            }
            ModGrid {
                anchors.top: installedHeading.bottom; anchors.topMargin: Theme.px(8)
                anchors.left: parent.left; anchors.right: parent.right; anchors.bottom: parent.bottom
                visible: view.viewMode === "grid"
                objectName: visible ? "installed-list" : ""
                app: view.app
                context: "installed"
                items: installedTab.items
                emptyText: "No mods are installed."
                onOpened: function(name) { view.opened(name) }
            }
        }

        Item {
            id: upgradesTab
            anchors.fill: parent
            visible: view.tab === "upgrades"
            readonly property var names: Object.keys(view.app.upgrades).sort()
            readonly property var items: names.map(function(name) { return view.app.packageNamed(name) || { name: name, description: "", downloadsAll: 0 } })
            Item {
                id: upgradesHeading
                width: parent.width; height: Theme.px(60)
                Label {
                    objectName: "no-upgrades"
                    visible: view.app.upgradeCount === 0
                    text: "Everything is up to date."; size: 17; muted: true; anchors.verticalCenter: parent.verticalCenter
                }
                Label {
                    visible: view.app.upgradeCount > 0
                    text: view.app.upgradeCount + (view.app.upgradeCount === 1 ? " upgrade available" : " upgrades available"); size: 16; bold: true
                    anchors.verticalCenter: parent.verticalCenter
                }
                Row {
                    anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter
                    spacing: Theme.px(10)
                    Button { id: upgradeAll; objectName: "upgrade-all"; visible: view.app.upgradeCount > 0; text: "Upgrade all"; primary: true; minHeight: 56; textSize: 18; onClicked: view.app.upgradeAll() }
                    IconButton {
                        objectName: "upgrades-view-toggle"
                        visible: view.app.upgradeCount > 0
                        icon: view.viewMode === "grid" ? "list" : "grid"
                        name: view.viewMode === "grid" ? "Switch to list view" : "Switch to card view"
                        onClicked: view.viewMode = view.viewMode === "grid" ? "list" : "grid"
                    }
                }
            }
            ListView {
                id: upgradeRows
                visible: view.viewMode === "list"
                anchors.top: upgradesHeading.bottom; anchors.topMargin: Theme.px(8)
                anchors.left: parent.left; anchors.right: parent.right; anchors.bottom: upgradesNote.top
                clip: true
                model: visible ? upgradesTab.names : []
                boundsBehavior: Flickable.StopAtBounds; flickDeceleration: 8000; maximumFlickVelocity: 5000; pixelAligned: true
                onMovementEnded: Eink.clear("scroll")
                delegate: Item {
                    objectName: "upgrade-" + modelData
                    width: upgradeRows.width
                    height: Theme.px(92)
                    readonly property bool staged: view.app.isStaged("upgrade", modelData)
                    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: Theme.px(1); color: Theme.rule; visible: !parent.staged }
                    // Staged: framed, with ✕ to take it out, as in the other lists.
                    Rectangle {
                        visible: parent.staged
                        anchors.fill: parent; anchors.topMargin: Theme.px(4); anchors.bottomMargin: Theme.px(4)
                        radius: Theme.px(10); color: "transparent"; border.color: Theme.ink; border.width: Theme.px(2.5)
                    }
                    Column {
                        anchors.verticalCenter: parent.verticalCenter
                        anchors.left: parent.left; anchors.leftMargin: parent.staged ? Theme.px(16) : 0
                        spacing: Theme.px(6)
                        Label { text: modelData; size: 20; bold: true }
                        Label { text: view.app.upgrades[modelData].from + " → " + view.app.upgrades[modelData].to; size: 16; muted: true }
                    }
                    MouseArea { anchors.fill: parent; onClicked: view.opened(modelData) }
                    Button {
                        objectName: "upgrade-button-" + modelData
                        visible: !parent.staged
                        anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter
                        text: "Upgrade"; emphasized: true
                        onClicked: view.app.toggleUpgrade(modelData)
                    }
                    IconButton {
                        objectName: "dont-upgrade-" + modelData
                        visible: parent.staged
                        anchors.right: parent.right; anchors.rightMargin: Theme.px(10); anchors.verticalCenter: parent.verticalCenter
                        icon: "close"; name: "Don't upgrade " + modelData
                        onClicked: view.app.toggleUpgrade(modelData)
                    }
                }
            }
            ModGrid {
                objectName: "upgrades-grid"
                visible: view.viewMode === "grid"
                anchors.top: upgradesHeading.bottom; anchors.topMargin: Theme.px(8)
                anchors.left: parent.left; anchors.right: parent.right; anchors.bottom: upgradesNote.top
                app: view.app
                context: "upgrades"
                items: upgradesTab.items
                onOpened: function(name) { view.opened(name) }
            }
            Label {
                id: upgradesNote
                anchors.bottom: parent.bottom
                text: "Upgrade and Upgrade all add to the same list of changes as installs and removals."; size: 15; muted: true; width: parent.width
            }
        }
    }
}
