import QtQuick

// "› 2 incompatible", as the desktop closes a list with the mods that do not suit this tablet; tapping it shows or hides them.
Item {
    id: toggle
    property int count: 0
    property bool open: false
    signal toggled()
    objectName: "incompatible-toggle"
    height: Theme.px(Theme.touch + 8)
    Row {
        anchors.verticalCenter: parent.verticalCenter
        spacing: Theme.px(8)
        Icon { name: toggle.open ? "down" : "next"; size: 18; color: Theme.muted; anchors.verticalCenter: parent.verticalCenter }
        Label { text: toggle.count + " incompatible"; size: 17; muted: true }
    }
    MouseArea { anchors.fill: parent; onClicked: toggle.toggled() }
}
