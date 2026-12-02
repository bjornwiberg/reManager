import QtQuick
import "components"
import "views"
import "lib/timezones.mjs" as Timezones

// veManager on the tablet. AppLoad loads this file (manifest.json "entry"); the backend (backend/entry) does the work. Root contract
// (AppLoad README): signal close, function unloading().
Rectangle {
    id: root
    // The Eink singleton, for the tests (which cannot import the components' singleton directly).
    readonly property var einkForTests: Eink
    objectName: "root"
    width: 1620
    height: 2160
    color: Theme.paper

    signal close()

    property string section: "mods"
    property string detailName: ""
    property string overlay: ""          // "", changes, applying
    property string flashText: ""

    // Sizes scale from the mockups' 810 x 1080 by the tighter of width and height, so landscape gets a wider layout rather than a taller
    // one that does not fit; but never so far that a touch target falls under 88 px: on a narrower screen (Paper Pro Move, or any
    // landscape) the layout gets a narrower or shorter area to fill instead, which it does, being built from anchors and flows.
    Binding { target: Theme; property: "u"; value: Math.max(Math.min(root.width / 810, root.height / 1080), 88 / Theme.touch) }
    Binding { target: Theme; property: "landscape"; value: root.height / Theme.u < 900 && root.width / Theme.u >= 900 }

    // AppLoad calls this before it unloads the frontend. Stop the backend too, unless something runs: then it finishes on its own
    // ("Close, keep installing") and the result is shown next time (handover, M4).
    function unloading() {
        if (!app.applying && !(app.operation && !app.operation.done))
            backend.terminate()
    }

    function requestClose() {
        if (app.applying || (app.operation && !app.operation.done))
            closeDialog.shown = true
        else
            root.close()
    }

    function showQr(title, url) {
        qrDialog.title = title
        qrDialog.url = url
        qrDialog.shown = true
    }

    Backend { id: backend }
    AppState {
        id: app
        backend: backend
        onFlash: function(message) { root.flashText = message; flashTimer.restart() }
        onApplyingChanged: if (applying) root.overlay = "applying"
    }
    Timer { id: flashTimer; interval: 4000; onTriggered: root.flashText = "" }

    // Header.
    // In landscape, Mods | System goes between the title and Close instead of under them.
    Item {
        id: header
        x: Theme.px(Theme.gutter); y: Theme.px(Theme.landscape ? 12 : 28)
        width: parent.width - Theme.px(Theme.gutter * 2)
        height: Theme.landscape ? Math.max(Theme.px(56), sections.height) : Theme.px(56 + 18) + sections.height
        Column {
            id: title
            spacing: Theme.px(2)
            Label { text: "veManager"; size: 36; bold: true }
            Label { objectName: "device-name"; text: app.deviceName; size: 17; muted: true }
        }
        Button {
            id: closeButton
            objectName: "close-button"
            anchors.right: parent.right
            text: "Close"; icon: "close"
            onClicked: root.requestClose()
        }
        Segmented {
            id: sections
            x: Theme.landscape ? title.width + Theme.px(32) : 0
            y: Theme.landscape ? 0 : Theme.px(56 + 18)
            width: Theme.landscape ? closeButton.x - x - Theme.px(32) : parent.width
            current: root.section
            options: [{ key: "mods", label: "Mods" }, { key: "system", label: "System", badge: app.autoUpdatesOn ? 1 : 0 }]
            onPicked: function(key) { root.section = key }
        }
    }

    // The last result, until dismissed, when nothing runs.
    Rectangle {
        id: resultBanner
        objectName: "result-banner"
        visible: !app.applying && !!app.applyResult && root.overlay === ""
        anchors.top: header.bottom; anchors.topMargin: visible ? Theme.px(18) : 0
        x: header.x; width: header.width
        height: visible ? Theme.px(84) : 0
        radius: Theme.px(12); border.color: Theme.ink; border.width: Theme.px(app.applyResult && (app.applyResult.outcome !== "succeeded" || app.safetyTitle(app.applyResult) !== "") ? 3 : 1.5)
        Column {
            anchors.left: parent.left; anchors.leftMargin: Theme.px(20)
            anchors.right: dismiss.left; anchors.rightMargin: Theme.px(12)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Theme.px(4)
            Label {
                size: 18; bold: true
                text: !app.applyResult ? "" : app.applyResult.outcome === "failed" && (!app.applyResult.safety || app.applyResult.safety.health === "checking" || app.applyResult.safety.health === "healthy") ? "Last changes failed"
                    : app.safetyTitle(app.applyResult) !== "" ? app.safetyTitle(app.applyResult)
                    : app.applyResult.outcome === "succeeded" ? "Last changes applied"
                    : app.applyResult.outcome === "stopped" ? "Last changes stopped" : "Last changes failed"
            }
            Label {
                objectName: "result-detail"
                size: 16; color: Theme.body; width: parent.width; elide: Text.ElideRight; wrapMode: Text.NoWrap
                text: !app.applyResult ? "" : app.applyResult.outcome === "failed" && !app.safetyTitle(app.applyResult).match(/undo|without mods/i) ? app.applyResult.error
                    : app.checkingInterface ? app.checkTimeLeft()
                    : app.applyResult.safety && app.applyResult.safety.message && app.safetyTitle(app.applyResult) !== "" ? app.applyResult.safety.message
                    : app.applyResult.outcome === "failed" ? app.applyResult.error
                    : app.applyResult.finishedAt ? "Finished " + new Date(app.applyResult.finishedAt).toLocaleString(Qt.locale(), Locale.ShortFormat) : ""
            }
        }
        MouseArea { anchors.left: parent.left; anchors.right: dismiss.left; anchors.top: parent.top; anchors.bottom: parent.bottom; onClicked: root.overlay = "applying" }
        IconButton { id: dismiss; objectName: "dismiss-result"; icon: "close"; name: "Dismiss message"
            anchors.right: parent.right; anchors.rightMargin: Theme.px(14); anchors.verticalCenter: parent.verticalCenter
            onClicked: app.dismissResult() }
    }

    Item {
        id: content
        anchors.top: resultBanner.bottom; anchors.topMargin: Theme.px(Theme.landscape ? 12 : 18)
        anchors.bottom: changesBar.top; anchors.bottomMargin: Theme.px(Theme.landscape ? 6 : 12)
        x: header.x; width: header.width
        ModsView {
            objectName: "mods-view"
            anchors.fill: parent
            visible: root.section === "mods"
            app: app
            onOpened: function(name) { root.detailName = name }
        }
        SystemView {
            objectName: "system-view"
            anchors.fill: parent
            visible: root.section === "system"
            app: app
            onChooseTimezone: timezoneDialog.shown = true
            onShowCommands: commandsDialog.shown = true
        }
    }

    ChangesBar {
        id: changesBar
        anchors.bottom: parent.bottom
        width: parent.width
        visible: root.section === "mods" && app.planCount > 0 && !app.applying
        count: app.planCount
        detail: app.solving ? "Checking…" : app.planDetail
        canApply: app.canApply
        onReview: root.overlay = "changes"
        onApply: app.apply()
    }

    Rectangle {
        objectName: "flash"
        visible: root.flashText !== ""
        anchors.bottom: changesBar.visible ? changesBar.top : parent.bottom; anchors.bottomMargin: Theme.px(16)
        anchors.horizontalCenter: parent.horizontalCenter
        width: Math.min(parent.width - Theme.px(80), flashLabel.implicitWidth + Theme.px(40))
        height: flashLabel.implicitHeight + Theme.px(24)
        radius: Theme.px(10); color: Theme.ink; z: 50
        Label { id: flashLabel; anchors.centerIn: parent; text: root.flashText; color: Theme.paper; size: 17; width: Math.min(implicitWidth, root.width - Theme.px(120)) }
    }

    // Full screens.
    ModDetailsView {
        objectName: "details-view"
        anchors.fill: parent
        visible: root.detailName !== "" && root.overlay === ""
        z: 10
        app: app
        name: root.detailName
        onBack: root.detailName = ""
        onShowQr: function(title, url) { root.showQr(title, url) }
    }
    ChangesView {
        objectName: "changes-view"
        anchors.fill: parent
        visible: root.overlay === "changes"
        z: 20
        app: app
        onBack: root.overlay = ""
        onApplied: root.overlay = "applying"
    }
    ApplyingView {
        objectName: "applying-view"
        anchors.fill: parent
        visible: root.overlay === "applying"
        z: 20
        app: app
        onDone: root.overlay = ""
        onCloseKeepGoing: root.close()
    }

    // A question an operation asks: the backend's dialog request (op:prompt).
    Dialog {
        id: promptDialog
        objectName: "prompt-dialog"
        shown: !!app.prompt
        title: app.prompt ? app.prompt.request.title : ""
        message: app.prompt ? [app.prompt.request.message, app.prompt.request.note].filter(function(t) { return !!t }).join("\n\n") : ""
        buttons: [
            Repeater {
                model: app.prompt ? (app.prompt.request.actions || []) : []
                delegate: Button { objectName: "prompt-action-" + modelData.id; text: modelData.label; primary: modelData.id === app.prompt.request.primaryAction
                    onClicked: app.respond(modelData.id) }
            },
            Button {
                objectName: "prompt-confirm"
                visible: !!app.prompt && (app.prompt.request.actions || []).length === 0
                text: app.prompt && app.prompt.request.confirmText ? app.prompt.request.confirmText : "OK"
                primary: true
                onClicked: app.respond("confirm")
            },
            Button {
                objectName: "prompt-cancel"
                visible: !!app.prompt && !app.prompt.request.infoOnly
                text: app.prompt && app.prompt.request.cancelText ? app.prompt.request.cancelText : "Cancel"
                onClicked: app.respond("cancel")
            }
        ]
    }

    // Snapshots (System › Safety): restoring and deleting ask first; a restore shows its progress and result, also after the interface
    // restart it causes. Over everything, as the other dialogs.
    Dialog {
        objectName: "restore-dialog"
        shown: !!app.restoreTarget
        title: app.restoreTarget ? "Restore the snapshot of " + app.snapshotTime(app.restoreTarget) + "?" : ""
        message: app.restoreDiffText()
        buttons: [
            Button {
                objectName: "restore-confirm"; text: "Restore"; primary: true
                enabled: !!app.restoreDiff && !app.restoreDiff.failed && ((app.restoreDiff.install || []).length + (app.restoreDiff.remove || []).length) > 0
                onClicked: { app.restoreSnapshot(app.restoreTarget.id); app.restoreTarget = null }
            },
            Button { objectName: "restore-cancel"; text: "Cancel"; onClicked: app.restoreTarget = null }
        ]
    }
    Dialog {
        objectName: "delete-dialog"
        shown: !!app.deleteTarget
        title: app.deleteTarget ? "Delete the snapshot of " + app.snapshotTime(app.deleteTarget) + "?" : ""
        message: !app.deleteTarget ? "" : (app.deleteTarget.knownGood ? "This is your known good snapshot. " : "")
            + "Saved package files no other snapshot uses are deleted with it. Your installed mods are not changed."
        buttons: [
            Button { objectName: "delete-confirm"; text: "Delete"; primary: true
                onClicked: { app.deleteSnapshot(app.deleteTarget.id); app.deleteTarget = null } },
            Button { objectName: "delete-cancel"; text: "Cancel"; onClicked: app.deleteTarget = null }
        ]
    }
    Dialog {
        objectName: "restore-progress"
        property var job: app.snapshotJob
        shown: !!job && job.kind === "restore"
        title: !job ? "" : !job.done ? "Restoring the snapshot" : job.ok ? "Snapshot restored" : "Restore failed"
        message: !job ? "" : !job.done ? (job.step || "Starting") + "…"
            : !job.ok ? job.error
            : "Your mods are back as they were in the snapshot." + ((job.notes || []).length ? "\n\n" + job.notes.join("\n") : "")
        buttons: [Button { objectName: "restore-progress-close"; text: "Close"; primary: true; visible: !!app.snapshotJob && app.snapshotJob.done
            onClicked: app.dismissSnapshotJob() }]
    }

    Dialog {
        id: qrDialog
        objectName: "qr-dialog"
        property string url: ""
        message: "Scan with a phone to open " + url
        QrCode { objectName: "qr-code"; text: qrDialog.url; width: Theme.px(360); anchors.horizontalCenter: parent.horizontalCenter }
        buttons: [Button { objectName: "qr-close"; text: "Close"; primary: true; onClicked: qrDialog.shown = false }]
    }

    Dialog {
        id: closeDialog
        objectName: "close-dialog"
        title: "Changes are being applied"
        message: "You can close veManager and the changes carry on. The interface restarts once they finish, and the result is shown when you open veManager again."
        buttons: [
            Button { objectName: "close-keep-going"; text: "Close, keep installing"; primary: true; onClicked: { closeDialog.shown = false; root.close() } },
            Button { objectName: "close-stay"; text: "Stay"; onClicked: closeDialog.shown = false }
        ]
    }

    Dialog {
        id: operationDialog
        objectName: "operation-dialog"
        shown: !!app.operation && !operationDismissed
        property bool operationDismissed: false
        property string operationId: app.operation ? app.operation.id : ""
        onOperationIdChanged: operationDismissed = false
        title: app.operation ? (app.operation.done ? (app.operation.ok ? "Done" : "Failed") : app.operation.title) : ""
        message: app.operation ? (app.operation.done ? (app.operation.ok ? app.operation.title + ": finished." : app.operation.error) : "Working…") : ""
        buttons: [Button { objectName: "operation-close"; visible: !!app.operation && app.operation.done; text: "Close"; primary: true
            onClicked: operationDialog.operationDismissed = true }]
    }

    Dialog {
        id: timezoneDialog
        objectName: "timezone-dialog"
        title: "Time zone"
        message: "Choose the tablet's time zone. Now: " + (app.timezone.deviceTimezone || "UTC")
        property int page: 0
        readonly property int perPage: 12
        Flow {
            width: parent.width
            spacing: Theme.px(10)
            Repeater {
                // The desktop's list (frontend/src/lib/timezones.ts), a page at a time.
                model: Timezones.IANA_TIMEZONES.slice(timezoneDialog.page * timezoneDialog.perPage, (timezoneDialog.page + 1) * timezoneDialog.perPage)
                delegate: Button {
                    objectName: "tz-" + modelData
                    text: modelData
                    onClicked: {
                        timezoneDialog.shown = false
                        app.call("DeviceService.SaveDeviceTimezone", [modelData])
                        app.runOperation("Setting the time zone", "DeviceService.SetDeviceTimezone", [modelData, app.device])
                    }
                }
            }
        }
        Pager {
            anchors.horizontalCenter: parent.horizontalCenter
            page: timezoneDialog.page
            pages: Math.ceil(Timezones.IANA_TIMEZONES.length / timezoneDialog.perPage)
            onMoved: function(p) { timezoneDialog.page = p }
        }
        buttons: [Button { text: "Cancel"; onClicked: timezoneDialog.shown = false }]
    }

    Dialog {
        id: commandsDialog
        objectName: "commands-dialog"
        title: "Mod commands"
        message: "Commands that installed mods offer."
        Column {
            width: parent.width
            spacing: Theme.px(10)
            Repeater {
                model: Object.keys(app.maintenance).filter(function(pkg) { return app.installed[pkg] !== undefined })
                delegate: Flow {
                    id: commandRow
                    property string pkg: modelData
                    width: parent.width
                    spacing: Theme.px(10)
                    Label { text: commandRow.pkg; size: 18; bold: true; width: parent.width }
                    Repeater {
                        model: app.maintenance[commandRow.pkg]
                        delegate: Button {
                            objectName: "command-" + modelData.id
                            text: modelData.label
                            onClicked: {
                                commandsDialog.shown = false
                                app.runOperation(modelData.progressLabel || modelData.label, "PackagesService.RunMaintenanceCommand", [commandRow.pkg, modelData.id, app.device])
                            }
                        }
                    }
                }
            }
        }
        buttons: [Button { text: "Close"; onClicked: commandsDialog.shown = false }]
    }

    // A tap anywhere that is not a control ends typing: under everything, it gets only the presses nothing else takes, and passes them on.
    Component.onCompleted: Keyboard.root = root
    MouseArea {
        anchors.fill: parent
        z: -1
        onPressed: function(mouse) { Keyboard.hide(); mouse.accepted = false }
    }

    // A view change clears the panel's ghosting (Eink.qml), as a page turn does.
    onSectionChanged: Eink.clear("section")
    onOverlayChanged: Eink.clear("overlay")
    onDetailNameChanged: Eink.clear("details")

    // Eink's fallback where xochitl's GhostBuster is not reachable: every pixel goes black and back.
    Rectangle {
        objectName: "eink-flash"
        anchors.fill: parent
        z: 1000
        color: "black"
        visible: Eink.flashing
    }
}
