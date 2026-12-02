import QtQuick
import "../components"

// System: what needs attention, how the tablet stands (automatic updates, the OS and whether the mods have builds for the next one, the
// hashtable), the device, and maintenance (restart the interface, rescan, sleep screen, time zone, mod commands).
Item {
    id: view
    property var app
    signal chooseTimezone()
    signal showCommands()

    // Three blocks: what needs attention, the status and the device, maintenance. Stacked; in landscape, two columns (maintenance on the
    // right). The view scrolls when taller than the screen.
    readonly property bool columns: Theme.landscape
    readonly property real gap: Theme.px(columns ? 32 : 20)
    readonly property real half: (width - gap) / 2
    property bool reviewOpen: false
    property alias scroller: scroller

    readonly property var compat: app.osCompat
    readonly property var willNotWork: compat ? (compat.incompatible || []) : []
    readonly property var willWork: compat ? (compat.compatible || []).concat(compat.noConstraint || []) : []
    function mods(n) { return n + (n === 1 ? " mod" : " mods") }
    // As the desktop words it (OSUpdatePackagesRow.tsx).
    function compatText() {
        if (!app.osUpdateAvailable) return ""
        if (!compat) return "Checking your mods against OS " + app.latestOS + "…"
        if (compat.fetchFailed) return "Could not check compatibility. You may be offline."
        if (willNotWork.length) return "<b>" + mods(willNotWork.length) + " won't work on OS " + app.latestOS + "</b> and must be removed first"
        return willWork.length ? "Your " + mods(willWork.length) + " already work on OS " + app.latestOS : "No mods installed"
    }
    function hashtabText() {
        var h = app.hashtab
        if (!h) return ""
        if (!h.installed) return "Not built yet"
        if (h.needsRebuild) return "<b>Needs rebuilding</b>: built for OS " + (h.hashtabVersion || "?") + ", the tablet runs " + (h.firmwareVersion || app.firmware)
        return "Current"
    }

    Flickable {
        id: scroller
        objectName: "system-scroller"
        anchors.fill: parent
        clip: true
        contentWidth: width
        contentHeight: Math.max(deviceBox.y + deviceBox.height, maintenanceBox.y + maintenanceBox.height) + Theme.px(12)
        interactive: contentHeight > height
        boundsBehavior: Flickable.StopAtBounds; flickDeceleration: 8000; maximumFlickVelocity: 5000; pixelAligned: true
        onMovementEnded: Eink.clear("scroll")

        // An OS update disables xovi and with it this app, so the way back is told here, before an update (handover, known risk 1 and M5b).
        // After an update this view cannot open, so it has no section of its own.
        Rectangle {
            id: attentionBox
            objectName: "attention-updates"
            visible: view.app.autoUpdatesOn
            width: view.columns ? view.half : parent.width
            height: attention.implicitHeight + Theme.px(36)
            radius: Theme.px(12)
            border.color: Theme.ink
            border.width: Theme.px(3)
            Column {
                id: attention
                anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top
                anchors.margins: Theme.px(20)
                spacing: Theme.px(10)
                Label { text: "Needs attention: automatic OS updates are on"; size: 20; bold: true; width: parent.width }
                Label { objectName: "attention-updates-text"; text: "An OS update turns mods off, veManager included. They stay off until you run vellum reenable over SSH, or use Reenable in reManager on a computer or phone. Turn automatic updates off below to choose when it happens."; size: 17; color: Theme.body; width: parent.width }
            }
        }

        Column {
            id: deviceBox
            y: view.app.autoUpdatesOn ? attentionBox.height + view.gap : 0
            width: view.columns ? view.half : parent.width
            spacing: Theme.px(10)
            Label { text: "STATUS"; size: 16; bold: true; font.letterSpacing: Theme.px(1.4) }
            Rectangle { width: parent.width; height: Theme.px(1.5); color: Theme.ink }
            StatusRow {
                title: "Automatic OS updates"
                detail: view.app.autoUpdatesOn ? "On" : "Off"
                actionText: view.app.autoUpdatesOn ? "Turn off" : "Turn on"
                actionName: view.app.autoUpdatesOn ? "disable-updates" : "enable-updates"
                actionEnabled: !view.app.operation || view.app.operation.done
                onActed: view.app.autoUpdatesOn
                    ? view.app.runOperation("Turning off automatic updates", "PackagesService.RunSystemTask", ["disable-updates", view.app.device])
                    : view.app.runOperation("Turning on automatic updates", "PackagesService.RunSystemTask", ["enable-updates", view.app.device])
            }
            // The OS, the newest reMarkable offers, and whether the installed mods have builds for it; installing stays with Settings.
            StatusRow {
                objectName: "os-row"
                title: "reMarkable OS"
                detail: (view.app.firmware || "unknown") + (view.app.osUpdateAvailable ? " → " + view.app.latestOS + " available"
                    : view.app.latestOS !== "" ? ", up to date" : view.app.osCheckFailed ? " (could not check for updates; offline?)" : "")
                note: view.compatText()
                actionText: view.app.osUpdateAvailable && view.compat && !view.compat.fetchFailed ? (view.reviewOpen ? "Hide" : "Review") : ""
                actionName: "review-os"
                onActed: view.reviewOpen = !view.reviewOpen
            }
            Column {
                objectName: "os-review"
                visible: view.reviewOpen && view.app.osUpdateAvailable && !!view.compat
                width: parent.width
                spacing: Theme.px(6)
                Label {
                    visible: view.willNotWork.length > 0
                    textFormat: Text.StyledText
                    text: "<b>Won't work on OS " + view.app.latestOS + ":</b> " + view.willNotWork.join(", ")
                    size: 16; width: parent.width
                }
                Label {
                    visible: view.willWork.length > 0
                    textFormat: Text.StyledText
                    text: "<b>Work on OS " + view.app.latestOS + ":</b> " + view.willWork.join(", ")
                    size: 16; color: Theme.body; width: parent.width
                }
                Label {
                    text: "Update in the tablet's Settings › Software. Mods stay off afterwards until vellum reenable is run over SSH, or Reenable in reManager on a computer or phone."
                    size: 15; muted: true; width: parent.width
                }
            }
            StatusRow {
                title: "Hashtable"
                detail: view.hashtabText()
                actionText: view.app.hashtab ? "Rebuild" : ""
                actionName: "rebuild-hashtable"
                actionEnabled: !view.app.operation || view.app.operation.done
                onActed: view.app.runOperation("Rebuilding the hashtable", "PackagesService.RunMaintenanceCommand", ["qt-resource-rebuilder", "rebuild_hashtable", view.app.device])
            }
            Item { width: 1; height: Theme.px(10) }
            Label { text: "DEVICE"; size: 16; bold: true; font.letterSpacing: Theme.px(1.4) }
            Rectangle { width: parent.width; height: Theme.px(1.5); color: Theme.ink }
            Repeater {
                model: [
                    { label: "Model", value: view.app.deviceInfo.model || ("reMarkable " + view.app.deviceName) },
                    { label: "Interface", value: !view.app.xochitl.running ? "Not running" : view.app.xochitl.xoviActive ? "Running, with xovi" : "Running, without mods" },
                    { label: "Time zone", value: view.app.timezone.deviceTimezone || "UTC" },
                    { label: "veManager", value: view.app.appVersion || "unknown" }
                ]
                delegate: Item {
                    objectName: "fact-" + modelData.label
                    width: parent.width
                    height: Theme.px(46)
                    Label { text: modelData.label; size: 18; muted: true; anchors.verticalCenter: parent.verticalCenter }
                    Label { objectName: "fact-value"; text: modelData.value; size: 18; bold: true; anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter }
                    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: Theme.px(1); color: Theme.rule }
                }
            }
        }

        Column {
            id: maintenanceBox
            x: view.columns ? view.half + view.gap : 0
            y: view.columns ? 0 : deviceBox.y + deviceBox.height + view.gap
            width: view.columns ? view.half : parent.width
            spacing: Theme.px(10)
            Label { text: "MAINTENANCE"; size: 16; bold: true; font.letterSpacing: Theme.px(1.4) }
            Grid {
                id: grid
                columns: 2
                spacing: Theme.px(12)
                width: parent.width
                property real cell: (width - spacing) / 2
                property bool busy: !!view.app.operation && !view.app.operation.done
                Button { objectName: "restart-interface"; width: grid.cell; minHeight: 54; textSize: 18; text: "Restart interface"; enabled: !grid.busy
                    onClicked: view.app.runOperation("Restarting the interface", "ConfigService.RestartXochitl", []) }
                Button { objectName: "rescan-library"; width: grid.cell; minHeight: 54; textSize: 18; text: "Rescan library"; enabled: !grid.busy
                    onClicked: view.app.runOperation("Rescanning the library", "ConfigService.RescanLibrary", []) }
                Button { objectName: "reset-sleep-screen"; width: grid.cell; minHeight: 54; textSize: 18; text: "Reset sleep screen"; enabled: !grid.busy
                    onClicked: view.app.runOperation("Resetting the sleep screen", "ConfigService.ResetSleepScreen", []) }
                Button { objectName: "set-timezone"; width: grid.cell; minHeight: 54; textSize: 18; text: "Set time zone"; enabled: !grid.busy
                    onClicked: view.chooseTimezone() }
                Button { objectName: "mod-commands"; width: grid.cell; minHeight: 54; textSize: 18; text: "Run mod commands"; enabled: !grid.busy
                    onClicked: view.showCommands() }
            }

            // Snapshots and automatic rollback (docs/port/M7-snapshots.md).
            Item { width: 1; height: Theme.px(14) }
            Label { text: "SAFETY"; size: 16; bold: true; font.letterSpacing: Theme.px(1.4) }
            Rectangle { width: parent.width; height: Theme.px(1.5); color: Theme.ink }
            StatusRow {
                title: "Automatic rollback"
                detail: view.app.autoRollback ? "On: if the interface keeps crashing after changes, your previous mods are put back" : "Off"
                actionText: view.app.autoRollback ? "Turn off" : "Turn on"
                actionName: "auto-rollback"
                onActed: view.app.setAutoRollback(!view.app.autoRollback)
            }
            StatusRow {
                objectName: "storage-row"
                visible: view.app.storageText() !== ""
                title: "Snapshot storage"
                detail: view.app.storageText()
                note: view.app.storageNote()
            }
            StatusRow {
                objectName: "snapshots-row"
                title: "Snapshots"
                detail: view.app.snapshots.length === 0 ? "None yet. One is taken before every change." : "Taken before every change; restore one to put that set of mods back."
                note: !view.app.snapshotJob ? ""
                    : !view.app.snapshotJob.done ? view.app.snapshotJob.step + "…"
                    : !view.app.snapshotJob.ok ? "<b>Failed:</b> " + view.app.snapshotJob.error
                    : (view.app.snapshotJob.kind === "restore" ? "Restored." : "Snapshot taken.") + ((view.app.snapshotJob.notes || []).length ? " " + view.app.snapshotJob.notes.join(" ") : "")
                actionText: "Take snapshot"
                actionName: "take-snapshot"
                actionEnabled: !view.app.safetyBusy && !view.app.applying && !view.app.checkingInterface
                onActed: view.app.takeSnapshot()
            }
            Repeater {
                model: view.app.snapshots.slice(0, 6)
                delegate: Item {
                    objectName: "snapshot-" + index
                    width: parent.width
                    height: Theme.px(68)
                    Column {
                        anchors.left: parent.left; anchors.right: remove.left; anchors.rightMargin: Theme.px(12)
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Theme.px(2)
                        Label {
                            size: 17; bold: modelData.knownGood; width: parent.width
                            text: Qt.formatDateTime(new Date(modelData.created), "d MMM yyyy, hh:mm") + (modelData.knownGood ? "  ★ Known good" : "")
                        }
                        Label {
                            size: 15; muted: true; width: parent.width
                            text: (modelData.reason === "pre-apply" ? "Before changes" : modelData.reason === "known-good" ? "After changes that worked" : "Taken by hand")
                                + " · " + modelData.mods + (modelData.mods === 1 ? " mod" : " mods") + (modelData.otherOS ? " · other OS version" : "")
                        }
                    }
                    IconButton {
                        id: remove
                        objectName: "delete-snapshot-" + index
                        icon: "trash"; name: "Delete snapshot"
                        anchors.right: restore.left; anchors.rightMargin: Theme.px(10); anchors.verticalCenter: parent.verticalCenter
                        enabled: !view.app.safetyBusy && !view.app.applying && !view.app.checkingInterface
                        onClicked: view.deleteTarget = modelData
                    }
                    Button {
                        id: restore
                        objectName: "restore-snapshot-" + index
                        anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter
                        text: "Restore…"; minHeight: 50; textSize: 16
                        enabled: !modelData.otherOS && !view.app.safetyBusy && !view.app.applying && !view.app.checkingInterface
                        onClicked: view.askRestore(modelData)
                    }
                    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: Theme.px(1); color: Theme.rule }
                }
            }
        }
    }

    // Restoring asks first, with what it would change.
    property var restoreTarget: null
    property var restoreDiff: null
    function askRestore(snap) {
        restoreTarget = snap
        restoreDiff = null
        app.snapshotDiff(snap.id, function(d) { restoreDiff = d || { install: [], remove: [], failed: true } })
    }
    function diffText(d) {
        if (!d) return "Working out what would change…"
        if (d.failed) return "Could not work out what would change."
        var lines = []
        ;(d.install || []).forEach(function(c) { lines.push(c.from ? "• " + c.name + " " + c.from + " → " + c.to : "• install " + c.name + " " + c.to) })
        ;(d.remove || []).forEach(function(n) { lines.push("• remove " + n) })
        if (!lines.length) return "The installed mods already match this snapshot."
        return lines.join("\n") + "\n\nThe interface restarts without mods while this happens, then with them, so veManager closes for a moment. Open it again to see the result."
    }
    // Deleting asks first.
    property var deleteTarget: null
    Dialog {
        objectName: "delete-dialog"
        shown: !!view.deleteTarget
        title: view.deleteTarget ? "Delete the snapshot of " + Qt.formatDateTime(new Date(view.deleteTarget.created), "d MMM yyyy, hh:mm") + "?" : ""
        message: !view.deleteTarget ? "" : (view.deleteTarget.knownGood ? "This is your known good snapshot. " : "")
            + "Saved package files no other snapshot uses are deleted with it. Your installed mods are not changed."
        buttons: [
            Button { objectName: "delete-confirm"; text: "Delete"; primary: true
                onClicked: { view.app.deleteSnapshot(view.deleteTarget.id); view.deleteTarget = null } },
            Button { objectName: "delete-cancel"; text: "Cancel"; onClicked: view.deleteTarget = null }
        ]
    }

    // A restore's progress, then its result (also after the restart it causes, from Backend.LastSnapshotJob).
    Dialog {
        objectName: "restore-progress"
        property var job: view.app.snapshotJob
        shown: !!job && job.kind === "restore"
        title: !job ? "" : !job.done ? "Restoring the snapshot" : job.ok ? "Snapshot restored" : "Restore failed"
        message: !job ? "" : !job.done ? (job.step || "Starting") + "…\n\nThe interface restarts without mods, then with them; veManager closes meanwhile."
            : !job.ok ? job.error
            : "Your mods are back as they were in the snapshot." + ((job.notes || []).length ? "\n\n" + job.notes.join("\n") : "")
        buttons: [Button { objectName: "restore-progress-close"; text: "Close"; primary: true; visible: !!parent && !!view.app.snapshotJob && view.app.snapshotJob.done
            onClicked: view.app.dismissSnapshotJob() }]
    }
    Dialog {
        objectName: "restore-dialog"
        shown: !!view.restoreTarget
        title: view.restoreTarget ? "Restore the snapshot of " + Qt.formatDateTime(new Date(view.restoreTarget.created), "d MMM yyyy, hh:mm") + "?" : ""
        message: view.diffText(view.restoreDiff)
        buttons: [
            Button {
                objectName: "restore-confirm"; text: "Restore"; primary: true
                enabled: !!view.restoreDiff && !view.restoreDiff.failed && ((view.restoreDiff.install || []).length + (view.restoreDiff.remove || []).length) > 0
                onClicked: { view.app.restoreSnapshot(view.restoreTarget.id); view.restoreTarget = null }
            },
            Button { objectName: "restore-cancel"; text: "Cancel"; onClicked: view.restoreTarget = null }
        ]
    }
}
