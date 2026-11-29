import QtQuick

// The two-way switch of the mockups (Mods | System, Overview | Changelog): the chosen option filled black.
Rectangle {
    id: control
    // [{key, label, badge}], badge a number shown beside the label when above 0.
    property var options: []
    property string current: ""
    property real optionHeight: 52
    signal picked(string key)

    implicitHeight: Theme.px(optionHeight + 10)
    radius: Theme.px(13)
    border.color: Theme.ink
    border.width: Theme.px(1.5)
    color: Theme.paper

    Row {
        anchors.fill: parent
        anchors.margins: Theme.px(5)
        spacing: Theme.px(6)
        Repeater {
            model: control.options
            delegate: Rectangle {
                objectName: "segment-" + modelData.key
                property bool chosen: modelData.key === control.current
                width: (control.width - Theme.px(10) - Theme.px(6) * (control.options.length - 1)) / control.options.length
                height: Theme.px(control.optionHeight)
                radius: Theme.px(9)
                color: chosen ? Theme.ink : Theme.paper
                Accessible.role: Accessible.PageTab
                Accessible.name: modelData.label
                Row {
                    anchors.centerIn: parent
                    spacing: Theme.px(10)
                    Text {
                        text: modelData.label
                        color: chosen ? Theme.paper : Theme.ink
                        font.pixelSize: Theme.px(19)
                        font.weight: chosen ? Font.Bold : Font.Medium
                        anchors.verticalCenter: parent.verticalCenter
                    }
                    Rectangle {
                        visible: (modelData.badge || 0) > 0
                        width: badgeText.implicitWidth + Theme.px(18)
                        height: badgeText.implicitHeight + Theme.px(2)
                        radius: Theme.px(12)
                        color: chosen ? Theme.paper : Theme.ink
                        anchors.verticalCenter: parent.verticalCenter
                        Text {
                            id: badgeText
                            anchors.centerIn: parent
                            text: modelData.badge || ""
                            color: chosen ? Theme.ink : Theme.paper
                            font.pixelSize: Theme.px(14)
                            font.weight: Font.Bold
                        }
                    }
                }
                MouseArea { anchors.fill: parent; onClicked: control.picked(modelData.key) }
            }
        }
    }
}
