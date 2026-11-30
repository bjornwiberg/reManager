import QtQuick

// Underlined tabs (Discover | Installed | Upgrades), each with an optional count.
Item {
    id: tabs
    // [{key, label, count}], count shown when defined.
    property var options: []
    property string current: ""
    signal picked(string key)
    implicitHeight: Theme.px(52)
    implicitWidth: row.implicitWidth

    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: Theme.px(1.5); color: Theme.ink }
    Row {
        id: row
        spacing: Theme.px(32)
        height: parent.height
        Repeater {
            model: tabs.options
            delegate: Item {
                objectName: "tab-" + modelData.key
                property bool chosen: modelData.key === tabs.current
                width: content.implicitWidth
                height: tabs.height
                Accessible.role: Accessible.PageTab
                Accessible.name: modelData.label
                Row {
                    id: content
                    spacing: Theme.px(8)
                    anchors.verticalCenter: parent.verticalCenter
                    Text {
                        text: modelData.label
                        color: chosen ? Theme.ink : Theme.muted
                        font.pixelSize: Theme.px(19)
                        font.weight: chosen ? Font.Bold : Font.Normal
                        anchors.verticalCenter: parent.verticalCenter
                    }
                    Rectangle {
                        visible: modelData.count !== undefined
                        width: count.implicitWidth + Theme.px(18)
                        height: count.implicitHeight + Theme.px(2)
                        radius: Theme.px(12)
                        border.color: Theme.ink
                        border.width: Theme.px(1.5)
                        anchors.verticalCenter: parent.verticalCenter
                        Text { id: count; anchors.centerIn: parent; text: modelData.count === undefined ? "" : modelData.count; font.pixelSize: Theme.px(14); font.weight: Font.Bold; color: Theme.ink }
                    }
                }
                Rectangle { visible: chosen; anchors.bottom: parent.bottom; width: parent.width; height: Theme.px(5); color: Theme.ink }
                MouseArea { anchors.fill: parent; onClicked: tabs.picked(modelData.key) }
            }
        }
    }
}
