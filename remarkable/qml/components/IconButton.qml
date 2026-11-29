import QtQuick

// A square icon-only button; name says what it does, for accessibility and tests.
Rectangle {
    id: button
    property string icon: ""
    property string name: ""
    property bool filledIcon: false
    property bool borderless: false
    property real side: Theme.touch
    signal clicked()

    Accessible.role: Accessible.Button
    Accessible.name: name
    width: Theme.px(side)
    height: Theme.px(side)
    radius: Theme.px(10)
    color: Theme.paper
    border.color: borderless ? Theme.paper : Theme.ink
    border.width: Theme.px(1.5)
    opacity: enabled ? 1 : 0.45

    Icon {
        anchors.centerIn: parent
        name: button.icon
        filled: button.filledIcon
    }
    MouseArea {
        anchors.fill: parent
        enabled: button.enabled
        onClicked: button.clicked()
    }
}
