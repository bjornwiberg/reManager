import QtQuick
import "../components"

// System: what needs attention, the device, and maintenance (restart the interface, rescan, sleep screen, time zone, mod commands).
Item {
    id: view
    property var app
    signal chooseTimezone()
    signal showCommands()

    // Pages instead of scrolling: when everything does not fit (a narrow screen wraps more), the last section goes to a second page.
    readonly property bool paged: main.implicitHeight + recovery.implicitHeight + Theme.px(20) > height
    property int page: 0
    onPagedChanged: if (!paged) page = 0

    Column {
        id: main
        visible: !view.paged || view.page === 0
        width: parent.width
        spacing: Theme.px(20)

        // An OS update disables xovi and with it this app, until it is re-enabled from a computer or phone (handover, known risk 1).
        Rectangle {
            objectName: "attention-updates"
            visible: view.app.autoUpdatesOn
            width: parent.width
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
                Label { text: "An OS update can break mods, and reManager itself won’t open until xovi is re-enabled from a computer or phone."; size: 17; color: Theme.body; width: parent.width }
                Button {
                    objectName: "disable-updates"
                    text: "Turn off automatic updates"; primary: true
                    enabled: !view.app.operation || view.app.operation.done
                    onClicked: view.app.runOperation("Turning off automatic updates", "PackagesService.RunSystemTask", ["disable-updates", view.app.device])
                }
            }
        }

        Column {
            width: parent.width
            spacing: Theme.px(10)
            Label { text: "DEVICE"; size: 16; bold: true; font.letterSpacing: Theme.px(1.4) }
            Rectangle { width: parent.width; height: Theme.px(1.5); color: Theme.ink }
            Repeater {
                model: [
                    { label: "Model", value: view.app.deviceInfo.model || ("reMarkable " + view.app.deviceName) },
                    { label: "OS version", value: view.app.firmware || "unknown" },
                    { label: "Interface", value: !view.app.xochitl.running ? "Not running" : view.app.xochitl.xoviActive ? "Running, with xovi" : "Running, without mods" },
                    { label: "Time zone", value: view.app.timezone.deviceTimezone || "UTC" }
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
            width: parent.width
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
                Button { objectName: "enable-updates"; width: grid.cell; minHeight: 54; textSize: 18; text: "Turn on updates"; enabled: !grid.busy; visible: !view.app.autoUpdatesOn
                    onClicked: view.app.runOperation("Turning on automatic updates", "PackagesService.RunSystemTask", ["enable-updates", view.app.device]) }
            }
        }
    }

    // After an OS update xovi is off and this app with it; this is the way back, shown before it is needed (handover, M5b).
    Column {
        id: recovery
        visible: !view.paged || view.page === 1
        y: view.paged ? 0 : main.implicitHeight + Theme.px(20)
        width: parent.width
        spacing: Theme.px(8)
        Label { text: "AFTER AN OS UPDATE"; size: 16; bold: true; font.letterSpacing: Theme.px(1.4) }
        Label { text: "An OS update turns mods off, and reManager with them. To turn them back on, run this over SSH, or use Reenable in reManager on a computer or phone:"; size: 16; color: Theme.body; width: parent.width }
        Rectangle {
            width: parent.width; height: Theme.px(48); radius: Theme.px(8)
            border.color: Theme.ink; border.width: Theme.px(1.5)
            Text { objectName: "reenable-command"; anchors.centerIn: parent; text: "vellum reenable"; font.family: "monospace"; font.pixelSize: Theme.px(19); color: Theme.ink }
        }
    }
    Pager {
        anchors.bottom: parent.bottom
        anchors.horizontalCenter: parent.horizontalCenter
        visible: view.paged
        page: view.page
        pages: 2
        onMoved: function(p) { view.page = p }
    }
}
