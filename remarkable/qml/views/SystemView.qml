import QtQuick
import "../components"

// System: what needs attention, the device, and maintenance (restart the interface, rescan, sleep screen, time zone, mod commands).
Item {
    id: view
    property var app
    signal chooseTimezone()
    signal showCommands()

    // Three blocks: what needs attention, the device, maintenance. Stacked as in the mockups. In landscape, two columns: attention
    // above the device, maintenance beside them; or, when attention and the device do not fit above each other, those two side by side
    // and maintenance on a second page. Widths depend only on the screen, so the heights that decide the layout do not change with it.
    readonly property bool columns: Theme.landscape
    readonly property real gap: Theme.px(columns ? 32 : 20)
    readonly property real half: (width - gap) / 2
    readonly property bool paged: columns && view.app.autoUpdatesOn && attentionBox.height + gap + deviceBox.height > height
    property int page: 0
    onPagedChanged: if (!paged) page = 0

    // An OS update disables xovi and with it this app, so the way back is told here, before an update (handover, known risk 1 and M5b).
    // After an update this view cannot open, so it has no section of its own.
    Rectangle {
        id: attentionBox
        objectName: "attention-updates"
        visible: view.app.autoUpdatesOn && (!view.paged || view.page === 0)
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
            Label { objectName: "attention-updates-text"; text: "An OS update turns mods off, reManager included. They stay off until you run vellum reenable over SSH, or use Reenable in reManager on a computer or phone."; size: 17; color: Theme.body; width: parent.width }
            Button {
                objectName: "disable-updates"
                text: "Turn off automatic updates"; primary: true
                enabled: !view.app.operation || view.app.operation.done
                onClicked: view.app.runOperation("Turning off automatic updates", "PackagesService.RunSystemTask", ["disable-updates", view.app.device])
            }
        }
    }

    Column {
        id: deviceBox
        visible: !view.paged || view.page === 0
        x: view.paged ? view.half + view.gap : 0
        y: view.paged || !view.app.autoUpdatesOn ? 0 : attentionBox.height + view.gap
        width: view.columns ? view.half : parent.width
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
        id: maintenanceBox
        visible: !view.paged || view.page === 1
        x: !view.columns ? 0 : view.paged ? (parent.width - width) / 2 : view.half + view.gap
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
            Button { objectName: "enable-updates"; width: grid.cell; minHeight: 54; textSize: 18; text: "Turn on updates"; enabled: !grid.busy; visible: !view.app.autoUpdatesOn
                onClicked: view.app.runOperation("Turning on automatic updates", "PackagesService.RunSystemTask", ["enable-updates", view.app.device]) }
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
