import QtQuick

// A button: outlined, or filled black when primary. No pressed animation; the e-ink panel shows the change on the next refresh.
Rectangle {
    id: button
    property string text: ""
    property string icon: ""
    property bool primary: false
    property bool emphasized: false
    property real textSize: 17
    property real minHeight: Theme.touch
    property alias label: caption
    signal clicked()

    Accessible.role: Accessible.Button
    Accessible.name: text
    implicitWidth: row.implicitWidth + Theme.px(icon && !text ? 0 : 36)
    implicitHeight: Theme.px(minHeight)
    radius: Theme.px(10)
    color: primary ? Theme.ink : Theme.paper
    border.color: Theme.ink
    border.width: primary ? 0 : Theme.px(emphasized ? 2.5 : 1.5)
    opacity: enabled ? 1 : 0.45

    Row {
        id: row
        anchors.centerIn: parent
        spacing: Theme.px(8)
        Icon {
            visible: button.icon !== ""
            name: button.icon
            color: button.primary ? Theme.paper : Theme.ink
            anchors.verticalCenter: parent.verticalCenter
        }
        Text {
            id: caption
            visible: button.text !== ""
            text: button.text
            color: button.primary ? Theme.paper : Theme.ink
            font.pixelSize: Theme.px(button.textSize)
            font.weight: button.primary ? Font.Bold : Font.DemiBold
            anchors.verticalCenter: parent.verticalCenter
        }
    }

    MouseArea {
        anchors.fill: parent
        enabled: button.enabled
        onClicked: button.clicked()
    }
}
