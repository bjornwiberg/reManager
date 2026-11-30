import QtQuick

// One mod in a list: name, description, downloads and age, a star, and the staging action for its state. One line of description, so
// every row has the height PagedMods counts on; the full text is in the mod's details.
Item {
    id: row
    property string name: ""
    property string description: ""
    property string meta: ""
    property bool starred: false
    // What the action button does: see ModActions.
    property string action: "add"
    property string reason: ""
    property string version: ""
    signal opened()
    signal starToggled()
    signal actionClicked()

    objectName: "mod-" + name
    implicitHeight: Math.max(texts.implicitHeight, Theme.px(Theme.touch)) + Theme.px(28)

    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: Theme.px(1); color: Theme.rule }

    // A staged change is framed (the desktop colours it green; e-ink has the border): solid to be added or upgraded, dashed to be
    // removed. Its content is set in from the frame.
    readonly property real inset: buttons.staged ? Theme.px(16) : 0
    DashedFrame {
        objectName: "removing-frame"
        visible: row.action === "removing"
        anchors.fill: parent; anchors.topMargin: Theme.px(4); anchors.bottomMargin: Theme.px(4)
    }
    Rectangle {
        objectName: "staged-frame"
        visible: buttons.staged && row.action !== "removing"
        anchors.fill: parent; anchors.topMargin: Theme.px(4); anchors.bottomMargin: Theme.px(4)
        radius: Theme.px(10); color: "transparent"
        border.color: Theme.ink; border.width: Theme.px(2.5)
    }
    Column {
        id: texts
        opacity: row.action === "incompatible" ? 0.55 : 1
        anchors.left: parent.left; anchors.leftMargin: row.inset
        anchors.right: buttons.left
        anchors.rightMargin: Theme.px(14)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Theme.px(6)
        // In landscape the downloads and age go on the name's line, so a page keeps more rows.
        Item {
            width: parent.width
            height: nameLabel.implicitHeight
            Label { id: nameLabel; text: row.name; size: 20; bold: true; width: parent.width - (inlineMeta.visible ? inlineMeta.width + Theme.px(16) : 0); elide: Text.ElideRight; wrapMode: Text.NoWrap }
            Label { id: inlineMeta; visible: Theme.landscape && row.meta !== ""; text: row.meta; size: 15; muted: true; wrapMode: Text.NoWrap; anchors.right: parent.right; anchors.baseline: nameLabel.baseline }
        }
        Label { visible: row.description !== ""; text: row.description; size: 16; color: Theme.body; width: parent.width; maximumLineCount: 1; elide: Text.ElideRight }
        Label { visible: !Theme.landscape && row.meta !== ""; text: row.meta; size: 15; muted: true; width: parent.width }
    }
    MouseArea { anchors.fill: texts; onClicked: row.opened() }

    ModActions {
        id: buttons
        anchors.right: parent.right; anchors.rightMargin: row.inset ? Theme.px(10) : 0
        anchors.verticalCenter: parent.verticalCenter
        name: row.name; action: row.action; starred: row.starred; reason: row.reason
        onStarToggled: row.starToggled()
        onActionClicked: row.actionClicked()
    }
}
