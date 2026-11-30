import QtQuick

// The Changes bar at the bottom of every Mods view: how many changes are staged and what they are, Show (the list, to review) and
// Apply (straight away), as the desktop's bar shows.
Rectangle {
    id: bar
    property int count: 0
    property string detail: ""
    property bool canApply: true
    signal review()
    signal apply()

    objectName: "changes-bar"
    visible: count > 0
    implicitHeight: visible ? Theme.px(88) : 0
    color: Theme.paper
    Rectangle { anchors.top: parent.top; width: parent.width; height: Theme.px(2.5); color: Theme.ink }

    Column {
        anchors.left: parent.left; anchors.leftMargin: Theme.px(Theme.gutter)
        anchors.right: buttons.left; anchors.rightMargin: Theme.px(14)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Theme.px(3)
        Row {
            spacing: Theme.px(10)
            Label { text: "Changes"; size: 19; bold: true }
            Rectangle {
                width: countText.implicitWidth + Theme.px(20); height: countText.implicitHeight + Theme.px(2)
                radius: Theme.px(12); color: Theme.ink; anchors.verticalCenter: parent.verticalCenter
                Text { id: countText; objectName: "changes-count"; anchors.centerIn: parent; text: bar.count; color: Theme.paper; font.pixelSize: Theme.px(15); font.weight: Font.Bold }
            }
        }
        Label { objectName: "changes-detail"; text: bar.detail; size: 15; muted: true; width: parent.width; elide: Text.ElideRight; wrapMode: Text.NoWrap }
    }
    MouseArea { anchors.left: parent.left; anchors.right: buttons.left; anchors.top: parent.top; anchors.bottom: parent.bottom; onClicked: bar.review() }
    Row {
        id: buttons
        anchors.right: parent.right; anchors.rightMargin: Theme.px(Theme.gutter)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Theme.px(14)
        Button { objectName: "changes-review"; text: "Show"; minHeight: 56; textSize: 18; onClicked: bar.review() }
        Button { objectName: "changes-apply"; text: "Apply"; primary: true; minHeight: 56; textSize: 18; enabled: bar.canApply; onClicked: bar.apply() }
    }
}
