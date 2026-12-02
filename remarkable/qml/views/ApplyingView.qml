import QtQuick
import "../components"

// Applying the changes: each mod's progress, the last lines of output, Stop, and "Close, keep installing"; then the result.
Rectangle {
    id: view
    property var app
    signal done()
    signal closeKeepGoing()
    color: Theme.paper

    readonly property var request: app.applyRequest || (app.applyResult ? app.applyResult.request : null) || {}
    readonly property var planned: request.planned || { remove: request.remove || [], upgrade: request.upgrade || [], install: request.install || [] }
    readonly property var result: app.applying ? null : app.applyResult
    readonly property var items: [].concat(
        (planned.remove || []).map(function(n) { return { name: n, verb: "Remove" } }),
        (planned.upgrade || []).map(function(n) { return { name: n, verb: "Upgrade" } }),
        (planned.install || []).map(function(n) { return { name: n, verb: "Install" } }))

    function stateOf(name) {
        if (app.progress.failed.indexOf(name) >= 0) return "failed"
        if (app.progress.done.indexOf(name) >= 0) return "done"
        if (app.progress.running.indexOf(name) >= 0) return "running"
        if (result && result.done && result.outcome === "succeeded") return "done"
        return "waiting"
    }

    Column {
        id: head
        x: Theme.px(Theme.gutter); y: Theme.px(40)
        width: parent.width - Theme.px(Theme.gutter * 2)
        spacing: Theme.px(10)
        Label {
            objectName: "applying-title"
            size: 36; bold: true; width: parent.width
            // A failed change says so first; the check of the interface after it is the line below.
            text: !view.result ? (view.app.stopRequested ? "Stopping…" : "Applying changes")
                : view.result.outcome === "failed" ? "Changes failed"
                : view.app.safetyTitle(view.result) !== "" ? view.app.safetyTitle(view.result)
                : view.result.outcome === "succeeded" ? "Changes applied"
                : view.result.outcome === "stopped" ? "Stopped"
                : "Changes failed"
        }
        Label {
            objectName: "applying-detail"
            width: parent.width; size: 17; color: Theme.body
            text: !view.result ? "The interface restarts once at the end. You can close veManager; the changes carry on and the result is shown next time. The tablet stays awake meanwhile; don’t put it to sleep with the power button, as that cuts off downloads."
                : view.result.outcome === "failed" ? "During " + view.result.phase + ": " + view.result.error
                : view.result.outcome === "stopped" ? "What finished before the stop stays applied."
                : (view.result.done || []).length + (view.result.done.length === 1 ? " step" : " steps") + " completed."
        }
        // Before the changes, a snapshot of the mods as they are; after, the check of the interface (docs/port/M7-snapshots.md).
        Label {
            objectName: "applying-safety"
            visible: text !== ""
            width: parent.width; size: 17; bold: true
            text: !view.result ? (view.app.applyStep ? "Saving your current mods first, to go back to if needed: " + view.app.applyStep : "")
                : view.result.safety && view.result.safety.health === "checking" ? (view.result.outcome === "failed" ? "Checking the interface after the changes: " : "") + "veManager watches the interface for 3 minutes. If it keeps crashing, your mods from before are put back by themselves."
                : view.result.safety && view.result.safety.health === "rolling-back" ? (view.result.safety.message || "") + (view.app.applyStep ? " " + view.app.applyStep + "…" : "")
                : view.app.safetyTitle(view.result) !== "" ? (view.result.safety.message || "")
                : view.result.safety && view.result.safety.health === "healthy" ? "The interface works with these changes; this set is now your known good one."
                : view.result.safety && view.result.safety.health === "not-watched" ? (view.result.safety.message || "") : ""
        }
    }

    Column {
        id: list
        anchors.top: head.bottom; anchors.topMargin: Theme.px(24)
        x: head.x; width: head.width
        Rectangle { width: parent.width; height: Theme.px(1.5); color: Theme.ink }
        Repeater {
            model: view.items.slice(0, 10)
            delegate: Item {
                objectName: "progress-" + modelData.name
                property string state: view.stateOf(modelData.name)
                width: list.width; height: Theme.px(60)
                Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: Theme.px(1); color: Theme.rule }
                Label { text: modelData.verb + " " + modelData.name; size: 19; bold: parent.state === "running"; anchors.verticalCenter: parent.verticalCenter }
                Label {
                    objectName: "progress-state"
                    anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter
                    size: 16; muted: parent.state === "waiting"; bold: parent.state === "failed"
                    text: parent.state === "done" ? "Done" : parent.state === "failed" ? "Failed" : parent.state === "running" ? "Working…" : "Waiting"
                }
            }
        }
    }

    Rectangle {
        anchors.top: list.bottom; anchors.topMargin: Theme.px(20)
        anchors.bottom: buttons.top; anchors.bottomMargin: Theme.px(20)
        x: head.x; width: head.width
        border.color: Theme.ink; border.width: Theme.px(1.5); radius: Theme.px(10)
        clip: true
        Text {
            objectName: "applying-output"
            anchors.left: parent.left; anchors.right: parent.right; anchors.bottom: parent.bottom; anchors.margins: Theme.px(14)
            text: view.app.output.slice(-14).join("\n")
            font.family: "monospace"; font.pixelSize: Theme.px(14)
            color: Theme.body
            wrapMode: Text.WrapAnywhere
        }
    }

    Row {
        id: buttons
        anchors.bottom: parent.bottom; anchors.bottomMargin: Theme.px(24)
        anchors.right: parent.right; anchors.rightMargin: Theme.px(Theme.gutter)
        spacing: Theme.px(14)
        Button { objectName: "applying-stop"; visible: !view.result; enabled: !view.app.stopRequested; text: "Stop"; icon: "stop"; minHeight: 56; textSize: 18
            onClicked: view.app.stop() }
        Button { objectName: "applying-close"; visible: !view.result; text: "Close, keep installing"; primary: true; minHeight: 56; textSize: 18
            onClicked: view.closeKeepGoing() }
        Button { objectName: "applying-retry"; visible: !!view.result && view.result.outcome !== "succeeded" && view.app.planCount > 0; text: "Retry"; minHeight: 56; textSize: 18
            onClicked: view.app.apply() }
        Button { objectName: "applying-done"; visible: !!view.result; text: "Done"; primary: true; minHeight: 56; textSize: 18
            // While the interface is checked, Done only closes this view: the banner shows the check until it ends (or its ✕ is tapped).
            onClicked: { if (!view.app.checkingInterface) view.app.dismissResult(); view.done() } }
    }
}
