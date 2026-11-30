import QtQuick

// A mod's star and its action, the same in a row and on a card. action: "add", "added" (staged, tap to take out), "remove",
// "removing" (staged), "upgrade", "upgrading", "none"; "installed" (Discover, as the desktop shows an installed mod there),
// "conflicts" and "incompatible" are labels with nothing to tap (the mod's details say more).
Row {
    id: actions
    property string name: ""
    property string action: "add"
    property bool starred: false
    // For "incompatible": why, as the desktop labels it ("Other models", "Needs OS 3.26 – 3.27").
    property string reason: ""
    signal starToggled()
    signal actionClicked()
    spacing: Theme.px(10)

    IconButton {
        objectName: "star-" + actions.name
        icon: "star"; filledIcon: actions.starred; borderless: true
        name: (actions.starred ? "Unstar " : "Star ") + actions.name
        onClicked: actions.starToggled()
    }
    IconButton {
        objectName: "action-" + actions.name
        visible: actions.action === "add" || actions.action === "remove"
        icon: actions.action === "add" ? "plus" : "trash"
        name: (actions.action === "add" ? "Stage install of " : "Stage removal of ") + actions.name
        onClicked: actions.actionClicked()
    }
    Rectangle {
        objectName: actions.action + "-" + actions.name
        visible: actions.action === "conflicts" || actions.action === "installed" || actions.action === "incompatible"
        width: badgeLabel.implicitWidth + Theme.px(28)
        height: Theme.px(40)
        radius: Theme.px(8)
        border.color: Theme.rule; border.width: Theme.px(1.5)
        anchors.verticalCenter: parent.verticalCenter
        Label { id: badgeLabel; anchors.centerIn: parent; text: actions.action === "installed" ? "Installed" : actions.action === "incompatible" ? (actions.reason || "Incompatible") : "Conflicts"; size: 15; color: Theme.body }
    }
    Button {
        objectName: "staged-" + actions.name
        visible: actions.action === "added" || actions.action === "removing" || actions.action === "upgrading" || actions.action === "upgrade"
        text: actions.action === "added" ? "Added" : actions.action === "removing" ? "Removing" : actions.action === "upgrading" ? "Upgrading" : "Upgrade"
        icon: actions.action === "upgrade" ? "" : "check"
        emphasized: actions.action === "upgrade"
        onClicked: actions.actionClicked()
    }
}
