import QtQuick
import "../components"
import "../js/markdown.mjs" as Markdown
import "../js/catalog.mjs" as Catalog
import "../lib/format.mjs" as Format

// Mod details as a full screen with Back: actions, facts, project and donate links as QR codes, the README as paged text, and the
// changelog (its releases).
Rectangle {
    id: view
    property var app
    property string name: ""
    property string tab: "overview"
    onTabChanged: Eink.clear("tab")
    property var readme: []
    property string readmeState: ""      // "", loading, failed, none
    property var releases: []
    signal back()
    signal showQr(string title, string url)

    color: Theme.paper
    // A mod the catalog does not list (sideloaded, as this app is until it is in the index, or since taken out) but that is installed
    // is described from what Vellum has installed (Backend.LocalPackageInfo), instead of not at all.
    property var localInfo: null
    readonly property bool inCatalog: !!app.packageNamed(name)
    readonly property var pkg: app.packageNamed(name) || (localInfo
        ? { name: name, description: localInfo.description, url: localInfo.webpage, license: localInfo.license, version: localInfo.version, depends: localInfo.depends }
        : { name: name, description: "", depends: [] })
    readonly property string action: app.actionFor(name)

    onNameChanged: load()
    Component.onCompleted: load()

    function load() {
        tab = "overview"
        localInfo = null
        if (name && !app.packageNamed(name) && app.installed[name] !== undefined) {
            var asked = name
            app.call("Backend.LocalPackageInfo", [name], function(info) { if (view.name === asked) localInfo = info })
        }
        readmeFlick.contentY = 0
        readme = []
        releases = []
        if (!name) return
        // Not view.pkg: its binding may not have caught up with the new name yet.
        var current = app.packageNamed(name) || {}
        var url = current.readmeUrl
        if (url) {
            readmeState = "loading"
            app.call("PackagesService.GetReadmeContent", [url], function(text) {
                readme = Markdown.toBlocks(text || "", url)
                readmeState = readme.length ? "" : "none"
            }, function() { readmeState = "failed" })
        } else if (name === "remanager-appload") {
            // This app's own README is in its resources (package.sh), for while the catalog does not list it.
            readmeState = "loading"
            var xhr = new XMLHttpRequest()
            xhr.onreadystatechange = function() {
                if (xhr.readyState !== XMLHttpRequest.DONE) return
                readme = Markdown.toBlocks(xhr.responseText || "")
                readmeState = readme.length ? "" : "none"
            }
            xhr.open("GET", Qt.resolvedUrl("../../README.md"))
            xhr.send()
        } else {
            readmeState = "none"
        }
        app.call("PackagesService.GetPackageReleases", [name], function(r) { releases = r || [] })
    }

    function statusLabel(status) {
        return ({ maintained: "Maintained", unmaintained: "Unmaintained", deprecated: "Deprecated" })[status] || status || "—"
    }
    // The lines are styled text, so a version constraint's < and > are escaped.
    function esc(text) { return String(text).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;") }
    function modelsText() {
        var names = { rm1: "reMarkable 1", rm2: "reMarkable 2", rmpp: "Paper Pro", rmppmove: "Paper Pro Move", rmppure: "Paper Pure" }
        var devices = view.pkg.devices || []
        if (!devices.length) return ""
        var text = devices.map(function(d) { return names[d] || d }).join(", ")
        return view.app.device && devices.indexOf(view.app.device) < 0 ? text + " <b>(not this tablet)</b>" : text
    }
    function baseName(entry) { return String(entry).split(/[<>=~]/)[0] }
    function dependenciesText() {
        var mine = view.app.installed[view.name] !== undefined
        return (view.pkg.depends || []).map(function(entry) {
            var dep = baseName(entry)
            var providers = view.app.packageNamed(dep) ? [] : view.app.packages.filter(function(p) { return (p.provides || []).indexOf(dep) >= 0 })
            if (providers.length) {
                var by = providers.filter(function(p) { return view.app.installed[p.name] !== undefined })[0]
                return view.esc(entry) + " (" + (by ? by.name + ", installed" : providers.map(function(p) { return p.name }).join(" or ")) + ")"
            }
            if (view.app.installed[dep] !== undefined) return view.esc(entry) + " (installed)"
            return view.esc(entry) + (mine ? "" : " (will be installed)")
        }).join(", ")
    }
    // Whether the mod suits this tablet, as the desktop says it (format.ts incompatibleReasonLabel, PackageDetailPanel's warning).
    function compatibilityText() {
        if (view.pkg.compatible === undefined) return ""
        var installed = view.app.installed[view.name] !== undefined
        if (view.pkg.compatible) return "Works on this tablet"
        var reason = Format.incompatibleReasonLabel(view.pkg)
        var mine = view.pkg.incompatibleReason === "device" ? view.app.deviceName : view.app.firmware ? "OS " + view.app.firmware : ""
        return (installed ? "<b>Installed, but no longer compatible</b>: " + view.esc(reason) : "<b>" + view.esc(reason) + "</b>") + (mine ? " (this tablet: " + view.esc(mine) + ")" : "")
    }
    function conflictsText() {
        return (view.pkg.conflicts || []).map(function(entry) {
            var name = baseName(entry)
            return view.esc(entry) + (view.app.installed[name] !== undefined ? " <b>(installed)</b>" : "")
        }).join(", ")
    }

    // Back above the name; in landscape, beside it. The actions and Overview | Changelog share a line in landscape, and the facts too.
    Button { id: backButton; objectName: "details-back"; x: head.x; y: Theme.px(Theme.landscape ? 12 : 28); z: 1; text: "Back"; icon: "back"; onClicked: view.back() }
    // The project's address on Back's line, to the right, with its QR code a tap away.
    Row {
        id: project
        visible: !!view.pkg.url
        z: 1
        anchors.right: head.right
        y: backButton.y
        height: backButton.height
        spacing: Theme.px(10)
        Label {
            objectName: "project-url"
            anchors.verticalCenter: parent.verticalCenter
            text: (view.pkg.url || "").replace(/^https?:\/\//, "")
            size: 15; muted: true; elide: Text.ElideLeft; wrapMode: Text.NoWrap
            width: Math.min(implicitWidth, head.width - backButton.width - qrButton.width - Theme.px(60))
        }
        Button {
            id: qrButton
            objectName: "project-qr"
            anchors.verticalCenter: parent.verticalCenter
            text: "QR"; icon: "qr"     // the same size as Back, on the same line
            onClicked: view.showQr(view.name, view.pkg.url)
        }
    }
    Column {
        id: head
        x: Theme.px(Theme.gutter); y: Theme.landscape ? backButton.y : backButton.y + backButton.height + Theme.px(18)
        width: parent.width - Theme.px(Theme.gutter * 2)
        spacing: Theme.px(18)
        Column {
            width: parent.width
            leftPadding: Theme.landscape ? backButton.width + Theme.px(24) : 0
            rightPadding: Theme.landscape && project.visible ? project.width + Theme.px(24) : 0
            spacing: Theme.px(6)
            Row {
                spacing: Theme.px(12)
                Label { objectName: "details-name"; text: view.name; size: 40; bold: true }
                Label { visible: !!view.pkg.upstreamAuthor; text: "by " + (view.pkg.upstreamAuthor || ""); size: 18; muted: true; anchors.baseline: parent.children[0].baseline }
            }
            Label { text: view.pkg.description || ""; size: 19; color: Theme.body; width: parent.width - parent.leftPadding - parent.rightPadding }
        }
        Grid {
            id: controls
            width: parent.width
            columns: Theme.landscape ? 2 : 1
            columnSpacing: Theme.px(24); rowSpacing: Theme.px(18)
            readonly property real cell: Theme.landscape ? (width - columnSpacing) / 2 : width
        Row {
            width: controls.cell
            spacing: Theme.px(12)
            Button {
                objectName: "details-action"
                width: (parent.width - star.width - (donate.visible ? donate.width + parent.spacing : 0) - parent.spacing)
                minHeight: 58; textSize: 18; emphasized: true
                // A staged change says what tapping does (take it out), as "Added" did not say whether the mod was installed.
                text: view.action === "add" || view.action === "conflicts" || view.action === "incompatible" ? "Add" : view.action === "added" ? "Don't install" : view.action === "remove" ? "Remove"
                    : view.action === "removing" ? "Don't remove" : "Don't upgrade"
                icon: view.action === "add" || view.action === "conflicts" || view.action === "incompatible" ? "plus" : view.action === "remove" ? "trash" : "close"
                enabled: view.action !== "conflicts" && view.action !== "incompatible"
                // reManager itself: removed over SSH only (its details say so below).
                visible: view.action !== "self"
                onClicked: view.app.act(view.name)
            }
            Button {
                id: donate
                objectName: "details-donate"
                visible: !!view.pkg.donateUrl
                text: "Donate"; icon: "heart"; minHeight: 58; textSize: 18
                onClicked: view.showQr("Donate to " + view.name, view.pkg.donateUrl)
            }
            IconButton {
                id: star
                objectName: "details-star"
                icon: "star"; filledIcon: view.app.isFavorite(view.name); side: 58
                name: (view.app.isFavorite(view.name) ? "Unstar " : "Star ") + view.name
                onClicked: view.app.toggleFavorite(view.name)
            }
        }
        Segmented {
            width: controls.cell
            optionHeight: 50
            current: view.tab
            options: [{ key: "overview", label: "Overview" }, { key: "changelog", label: "Changelog" }]
            onPicked: function(key) { view.tab = key }
        }
        }
    }

    Item {
        id: body
        anchors.top: head.bottom; anchors.topMargin: Theme.px(20)
        anchors.left: head.left; anchors.right: head.right
        anchors.bottom: parent.bottom; anchors.bottomMargin: Theme.px(24)

        Column {
            id: overview
            visible: view.tab === "overview"
            width: parent.width
            spacing: Theme.px(18)
            Grid {
                id: facts
                width: parent.width
                columns: Theme.landscape ? 6 : 3
                columnSpacing: Theme.px(24)
                Repeater {
                    // For a mod the catalog does not list, only what Vellum has installed is known: no dates, status or downloads.
                    model: (view.inCatalog ? [
                        { label: "Version", value: view.app.installed[view.name] || view.pkg.version || "—" },
                        { label: "Updated", value: view.pkg.released ? Format.formatDateFull(Date.parse(view.pkg.released) / 1000) : "—" },
                        { label: "License", value: view.pkg.license || "Unknown" },
                        { label: "Status", value: view.statusLabel(view.pkg.status) },
                        { label: "Downloads", value: Format.formatCount(view.pkg.downloadsAll || 0) },
                        { label: "OS", value: Format.formatOsRange(view.pkg) || "any" }
                    ] : [
                        { label: "Version", value: view.app.installed[view.name] || "—" },
                        { label: "License", value: view.pkg.license || "Unknown" },
                        { label: "Installed size", value: view.localInfo && view.localInfo.size ? view.localInfo.size : "—" }
                    ])
                    delegate: Column {
                        width: (overview.width - facts.columnSpacing * (facts.columns - 1)) / facts.columns
                        spacing: Theme.px(3)
                        topPadding: Theme.px(10); bottomPadding: Theme.px(10)
                        Label { text: modelData.label; size: 14; muted: true }
                        Label { objectName: "fact-" + modelData.label; text: modelData.value; size: 17; bold: true; width: parent.width; elide: Text.ElideRight; wrapMode: Text.NoWrap }
                    }
                }
            }
            // As the desktop's details column (PackageDetailPanel.tsx): models, dependencies, conflicts and categories, a line each.
            Repeater {
                model: [
                    { key: "compatibility", label: "Compatibility", text: view.compatibilityText() },
                    { key: "models", label: "Models", text: view.modelsText() },
                    { key: "dependencies", label: "Dependencies", text: view.dependenciesText() },
                    { key: "conflicts", label: "Conflicts", text: view.conflictsText() },
                    { key: "categories", label: "Categories", text: (view.pkg.categories || []).map(Catalog.categoryLabel).join(", ") }
                ]
                delegate: Label {
                    objectName: "details-" + modelData.key
                    visible: modelData.text !== ""
                    width: overview.width
                    textFormat: Text.StyledText
                    text: "<font color=\"" + Theme.muted + "\">" + modelData.label + "</font>&nbsp;&nbsp;" + modelData.text
                    size: 16
                }
            }
            Label {
                objectName: "details-self"
                visible: view.action === "self"
                textFormat: Text.StyledText
                text: "This is reManager itself, so it is not removed from here. To remove it, run <b>vellum del remanager-appload</b> over SSH."
                size: 16; width: parent.width
            }
            Label {
                objectName: "details-not-in-catalog"
                visible: !view.inCatalog && view.app.installed[view.name] !== undefined
                text: "Not in the Vellum catalog (sideloaded, or no longer listed), so this is what Vellum has installed."
                size: 16; muted: true; width: parent.width
            }
            Label {
                objectName: "details-conflict-reason"
                visible: view.app.conflictText(view.name) !== ""
                text: view.app.conflictText(view.name)
                size: 16; bold: true; width: parent.width
            }
        }
        // The README, scrolling (ghosting cleared once a scroll stops); tapping a block with links shows the first as a QR code.
        Item {
            id: readmeArea
            visible: view.tab === "overview"
            anchors.top: parent.top; anchors.topMargin: overview.height + Theme.px(20)
            anchors.left: parent.left; anchors.right: parent.right; anchors.bottom: parent.bottom
            Rectangle { width: parent.width; height: Theme.px(1.5); color: Theme.ink }
            Label {
                y: Theme.px(16)
                visible: view.readmeState !== ""
                objectName: "readme-state"
                text: view.readmeState === "loading" ? "Loading the README…" : view.readmeState === "failed" ? "The README could not be loaded." : "This mod has no README."
                size: 17; muted: true
            }
            Flickable {
                id: readmeFlick
                objectName: "readme-flickable"
                anchors.fill: parent
                anchors.topMargin: Theme.px(16)
                clip: true
                contentWidth: width
                contentHeight: readmeBlocks.height
                boundsBehavior: Flickable.StopAtBounds
                flickDeceleration: 8000
                maximumFlickVelocity: 5000
                pixelAligned: true
                onMovementEnded: Eink.clear("scroll")
                onMovementStarted: Keyboard.hide()
                Column {
                    id: readmeBlocks
                    width: readmeFlick.width
                    spacing: Theme.px(10)
                    Repeater {
                        model: view.readme || []
                        delegate: Item {
                            width: parent.width
                            height: modelData.kind === "images" ? pictures.height : block.implicitHeight
                            // Images and badges, as pictures (badges small, in a row; other images the width of the text at most). One
                            // that does not load (offline, or a format the tablet cannot read) shows its alt text.
                            Flow {
                                id: pictures
                                objectName: "readme-images"
                                visible: modelData.kind === "images"
                                width: parent.width
                                spacing: Theme.px(8)
                                Repeater {
                                    model: modelData.kind === "images" ? modelData.items : []
                                    delegate: Item {
                                        readonly property bool badge: /shields\.io|badge|\.svg(\?|$)/i.test(modelData.src)
                                        readonly property bool failed: picture.status === Image.Error
                                        width: failed ? alt.implicitWidth : picture.width
                                        height: failed ? alt.implicitHeight : picture.height
                                        Image {
                                            id: picture
                                            visible: !parent.failed
                                            source: modelData.src
                                            asynchronous: true
                                            fillMode: Image.PreserveAspectFit
                                            readonly property real ratio: sourceSize.height > 0 ? sourceSize.width / sourceSize.height : 4
                                            height: parent.badge ? Theme.px(26) : Math.min(Theme.px(560), pictures.width / ratio)
                                            width: parent.badge ? height * ratio : Math.min(pictures.width, height * ratio)
                                            sourceSize.height: parent.badge ? Theme.px(26) * 2 : 0
                                        }
                                        Label { id: alt; visible: parent.failed; text: "[" + (modelData.alt || "image") + "]"; size: 15; muted: true }
                                    }
                                }
                            }
                            Label {
                                id: block
                                visible: modelData.kind !== "images"
                                width: parent.width
                                text: modelData.kind === "list" ? modelData.items.map(function(i) { return "•  " + i }).join("\n") : (modelData.text || "")
                                size: modelData.kind === "heading" ? (modelData.level <= 1 ? 24 : 20) : 17
                                bold: modelData.kind === "heading"
                                color: modelData.kind === "heading" ? Theme.ink : Theme.body
                                font.family: modelData.kind === "code" ? "monospace" : Qt.application.font.family
                                lineHeight: 1.3
                            }
                            MouseArea {
                                anchors.fill: parent
                                enabled: modelData.links.length > 0
                                onClicked: view.showQr(modelData.links[0].text, modelData.links[0].url)
                            }
                        }
                    }
                }
            }
        }

        Column {
            visible: view.tab === "changelog"
            width: parent.width
            spacing: 0
            Label { visible: view.releases.length === 0; text: "No releases listed."; size: 17; muted: true }
            Repeater {
                model: view.releases.slice(0, 12)
                delegate: Item {
                    objectName: "release-" + modelData.version
                    width: parent.width
                    height: Theme.px(68)
                    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: Theme.px(1); color: Theme.rule }
                    Column {
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Theme.px(4)
                        Label { text: modelData.version + (modelData.version === view.app.installed[view.name] ? "  (installed)" : ""); size: 18; bold: true }
                        Label {
                            text: (modelData.released ? Format.formatDateFull(Date.parse(modelData.released) / 1000) : "") + "  ·  OS " + (Format.formatOsRange(modelData) || "any")
                                  + (modelData.compatible === false ? "  ·  not for this tablet" : "")
                            size: 15; muted: true
                        }
                    }
                }
            }
        }
    }
}
