import QtQuick
import "../components"
import "../js/markdown.mjs" as Markdown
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
    readonly property var pkg: app.packageNamed(name) || { name: name, description: "", depends: [] }
    readonly property string action: app.actionFor(name)

    onNameChanged: load()
    Component.onCompleted: load()

    function load() {
        tab = "overview"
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
                readme = Markdown.toBlocks(text || "")
                readmeState = readme.length ? "" : "none"
            }, function() { readmeState = "failed" })
        } else {
            readmeState = "none"
        }
        app.call("PackagesService.GetPackageReleases", [name], function(r) { releases = r || [] })
    }

    // Back above the name; in landscape, beside it. The actions and Overview | Changelog share a line in landscape, and the facts too.
    Button { id: backButton; objectName: "details-back"; x: head.x; y: Theme.px(Theme.landscape ? 12 : 28); z: 1; text: "Back"; icon: "back"; onClicked: view.back() }
    Column {
        id: head
        x: Theme.px(Theme.gutter); y: Theme.landscape ? backButton.y : backButton.y + backButton.height + Theme.px(18)
        width: parent.width - Theme.px(Theme.gutter * 2)
        spacing: Theme.px(18)
        Column {
            width: parent.width
            leftPadding: Theme.landscape ? backButton.width + Theme.px(24) : 0
            spacing: Theme.px(6)
            Row {
                spacing: Theme.px(12)
                Label { objectName: "details-name"; text: view.name; size: 40; bold: true }
                Label { visible: !!view.pkg.upstreamAuthor; text: "by " + (view.pkg.upstreamAuthor || ""); size: 18; muted: true; anchors.baseline: parent.children[0].baseline }
            }
            Label { text: view.pkg.description || ""; size: 19; color: Theme.body; width: parent.width - parent.leftPadding }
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
                text: view.action === "add" ? "Add" : view.action === "added" ? "Added" : view.action === "remove" ? "Remove"
                    : view.action === "removing" ? "Removing" : "Upgrading"
                icon: view.action === "add" ? "plus" : view.action === "remove" ? "trash" : "check"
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
                    model: [
                        { label: "Version", value: view.pkg.version || view.app.installed[view.name] || "—" },
                        { label: "Updated", value: view.pkg.released ? Format.formatDateFull(Date.parse(view.pkg.released) / 1000) : "—" },
                        { label: "License", value: view.pkg.license || "—" },
                        { label: "Status", value: view.pkg.status || "—" },
                        { label: "Downloads", value: Format.formatCount(view.pkg.downloadsAll || 0) },
                        { label: "OS", value: Format.formatOsRange(view.pkg) || "any" }
                    ]
                    delegate: Column {
                        width: (overview.width - facts.columnSpacing * (facts.columns - 1)) / facts.columns
                        spacing: Theme.px(3)
                        topPadding: Theme.px(10); bottomPadding: Theme.px(10)
                        Label { text: modelData.label; size: 14; muted: true }
                        Label { objectName: "fact-" + modelData.label; text: modelData.value; size: 17; bold: true; width: parent.width; elide: Text.ElideRight; wrapMode: Text.NoWrap }
                    }
                }
            }
            Label {
                visible: (view.pkg.depends || []).length > 0
                text: "Dependencies: " + (view.pkg.depends || []).map(function(d) { return d + (view.app.installed[d] !== undefined ? " (installed)" : "") }).join(", ")
                size: 16; width: parent.width
            }
            Rectangle {
                visible: !!view.pkg.url
                width: parent.width; height: Theme.px(80)
                radius: Theme.px(12); border.color: Theme.ink; border.width: Theme.px(1.5)
                Column {
                    anchors.left: parent.left; anchors.leftMargin: Theme.px(18); anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - qrButton.width - Theme.px(48)
                    spacing: Theme.px(4)
                    Label { text: "PROJECT"; size: 14; bold: true }
                    Label { objectName: "project-url"; text: (view.pkg.url || "").replace(/^https?:\/\//, ""); size: 17; font.family: "monospace"; width: parent.width; elide: Text.ElideRight; wrapMode: Text.NoWrap }
                }
                Button {
                    id: qrButton
                    objectName: "project-qr"
                    anchors.right: parent.right; anchors.rightMargin: Theme.px(14); anchors.verticalCenter: parent.verticalCenter
                    text: "Show QR"; icon: "qr"
                    onClicked: view.showQr(view.name, view.pkg.url)
                }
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
                            height: block.implicitHeight
                            Label {
                                id: block
                                width: parent.width
                                text: modelData.kind === "list" ? modelData.items.map(function(i) { return "•  " + i }).join("\n") : modelData.text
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
