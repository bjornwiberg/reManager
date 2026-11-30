import QtQuick

// One mod in a list: name, description, downloads and age, a star, and the staging action for its state. One line of description, so
// every row has the height PagedMods counts on; the full text is in the mod's details.
Item {
    id: row
    property string name: ""
    property string description: ""
    property string meta: ""
    property bool starred: false
    // What the action button does: "add", "added" (staged, tap to take out), "remove", "removing" (staged), "upgrade", "upgrading", "none";
    // "conflicts" shows that the mod cannot be added, with nothing to tap (its details say what it conflicts with).
    property string action: "add"
    property string version: ""
    signal opened()
    signal starToggled()
    signal actionClicked()

    objectName: "mod-" + name
    implicitHeight: Math.max(texts.implicitHeight, Theme.px(Theme.touch)) + Theme.px(28)

    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: Theme.px(1); color: Theme.rule }

    Column {
        id: texts
        anchors.left: parent.left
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

    Row {
        id: buttons
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        spacing: Theme.px(10)
        IconButton {
            objectName: "star-" + row.name
            icon: "star"; filledIcon: row.starred; borderless: true
            name: (row.starred ? "Unstar " : "Star ") + row.name
            onClicked: row.starToggled()
        }
        IconButton {
            objectName: "action-" + row.name
            visible: row.action !== "none" && (row.action === "add" || row.action === "remove")
            icon: row.action === "add" ? "plus" : "trash"
            name: (row.action === "add" ? "Stage install of " : "Stage removal of ") + row.name
            onClicked: row.actionClicked()
        }
        Rectangle {
            objectName: "conflicts-" + row.name
            visible: row.action === "conflicts"
            width: conflictsLabel.implicitWidth + Theme.px(28)
            height: Theme.px(40)
            radius: Theme.px(8)
            border.color: Theme.rule; border.width: Theme.px(1.5)
            anchors.verticalCenter: parent.verticalCenter
            Label { id: conflictsLabel; anchors.centerIn: parent; text: "Conflicts"; size: 15; color: Theme.body }
        }
        Button {
            objectName: "staged-" + row.name
            visible: row.action === "added" || row.action === "removing" || row.action === "upgrading" || row.action === "upgrade"
            text: row.action === "added" ? "Added" : row.action === "removing" ? "Removing" : row.action === "upgrading" ? "Upgrading" : "Upgrade"
            icon: row.action === "upgrade" ? "" : "check"
            emphasized: row.action === "upgrade"
            onClicked: row.actionClicked()
        }
    }
}
