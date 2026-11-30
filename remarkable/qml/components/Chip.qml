import QtQuick

// A category chip: label and optional count, filled black when chosen. The count is in a monospace font, so the chips beside it do not
// shift when it changes (starring a mod changes Starred's).
Rectangle {
    id: chip
    property string text: ""
    property var count
    property bool chosen: false
    property bool menu: false
    signal clicked()
    implicitWidth: row.implicitWidth + Theme.px(32)
    implicitHeight: Theme.px(46)
    radius: Theme.px(10)
    color: chosen ? Theme.ink : Theme.paper
    border.color: Theme.ink
    border.width: Theme.px(1.5)
    Row {
        id: row
        anchors.centerIn: parent
        spacing: Theme.px(4)
        Text { text: chip.text; color: chip.chosen ? Theme.paper : Theme.ink; font.pixelSize: Theme.px(17); font.weight: Font.DemiBold; anchors.verticalCenter: parent.verticalCenter }
        Text { visible: chip.count !== undefined; text: chip.count === undefined ? "" : chip.count; color: chip.chosen ? Theme.paper : Theme.muted; font.pixelSize: Theme.px(17); font.family: "monospace"; anchors.verticalCenter: parent.verticalCenter }
        Icon { visible: chip.menu; name: "down"; size: 18; stroke: 2.5; color: chip.chosen ? Theme.paper : Theme.ink; anchors.verticalCenter: parent.verticalCenter }
    }
    MouseArea { anchors.fill: parent; onClicked: chip.clicked() }
}
