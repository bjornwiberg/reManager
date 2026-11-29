import QtQuick

// A modal card over the view, for questions during an operation, QR codes and confirmations. The page behind is covered in white, not
// dimmed, as dimming is a gradient of grey on e-ink.
Item {
    id: dialog
    property string title: ""
    property string message: ""
    default property alias content: body.data
    property alias buttons: buttonRow.data
    property bool shown: false
    visible: shown
    z: 100
    anchors.fill: parent

    Rectangle { anchors.fill: parent; color: Theme.paper }
    MouseArea { anchors.fill: parent }   // swallow taps on what is behind

    Rectangle {
        anchors.centerIn: parent
        width: parent.width - Theme.px(Theme.gutter * 2)
        height: column.implicitHeight + Theme.px(48)
        radius: Theme.px(14)
        border.color: Theme.ink
        border.width: Theme.px(3)
        color: Theme.paper
        Column {
            id: column
            anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top
            anchors.margins: Theme.px(24)
            spacing: Theme.px(16)
            Label { objectName: "dialog-title"; text: dialog.title; size: 24; bold: true; width: parent.width }
            Label { visible: dialog.message !== ""; objectName: "dialog-message"; text: dialog.message; size: 17; color: Theme.body; width: parent.width }
            Column { id: body; width: parent.width; spacing: Theme.px(12) }
            Flow { id: buttonRow; width: parent.width; spacing: Theme.px(12); layoutDirection: Qt.RightToLeft }
        }
    }
}
