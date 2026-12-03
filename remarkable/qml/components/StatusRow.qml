import QtQuick

// A status line in System, as the desktop's: what, how it stands (a line or two), and the action for it on the right.
Item {
    id: row
    property string title: ""
    property string detail: ""
    property string note: ""
    property string actionText: ""
    property string actionName: ""
    property bool actionEnabled: true
    signal acted()
    width: parent ? parent.width : 0
    height: Math.max(texts.implicitHeight, action.visible ? action.height : 0) + Theme.px(24)

    Column {
        id: texts
        anchors.left: parent.left; anchors.right: action.visible ? action.left : parent.right; anchors.rightMargin: Theme.px(14)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Theme.px(3)
        Label { text: row.title; size: 18; bold: true; width: parent.width }
        Label { objectName: row.actionName ? row.actionName + "-detail" : ""; visible: row.detail !== ""; text: row.detail; size: 16; muted: true; width: parent.width; textFormat: Text.StyledText }
        Label { objectName: row.actionName ? row.actionName + "-note" : ""; visible: row.note !== ""; text: row.note; size: 15; color: Theme.body; width: parent.width; textFormat: Text.StyledText }
    }
    Button {
        id: action
        objectName: row.actionName
        visible: row.actionText !== ""
        anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter
        text: row.actionText; minHeight: 54; textSize: 17
        enabled: row.actionEnabled
        onClicked: row.acted()
    }
    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: Theme.px(1); color: Theme.rule }
}
