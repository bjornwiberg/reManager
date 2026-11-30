import QtQuick

// The search field. The tablet's keyboard covers the bottom of the screen, Apply included, so it goes away on Enter, on Clear, and
// whenever Keyboard.hide() is called (a tap elsewhere, another view, a page turn).
Rectangle {
    id: field
    property alias text: input.text
    readonly property bool typing: input.activeFocus
    property string placeholder: "Search mods…"
    signal accepted()
    implicitHeight: Theme.px(56)
    radius: Theme.px(10)
    border.color: Theme.ink
    border.width: Theme.px(1.5)
    Icon { id: glass; name: "search"; anchors.left: parent.left; anchors.leftMargin: Theme.px(16); anchors.verticalCenter: parent.verticalCenter }
    TextInput {
        id: input
        objectName: "search-input"
        anchors.left: glass.right; anchors.leftMargin: Theme.px(12)
        anchors.right: clear.left; anchors.rightMargin: Theme.px(8)
        anchors.verticalCenter: parent.verticalCenter
        font.pixelSize: Theme.px(18)
        color: Theme.ink
        clip: true
        onAccepted: { field.accepted(); Keyboard.hide() }
        Text { visible: !input.text && !input.activeFocus; text: field.placeholder; color: Theme.muted; font: input.font }
    }
    IconButton {
        id: clear
        visible: input.text !== ""
        icon: "close"; name: "Clear search"; borderless: true; side: 44
        anchors.right: parent.right; anchors.rightMargin: Theme.px(6)
        anchors.verticalCenter: parent.verticalCenter
        onClicked: { input.text = ""; Keyboard.hide() }
    }
}
