import QtQuick

// A dropdown menu (the desktop's DropdownMenu): opened under the item it belongs to, groups of items with a line between them, the
// current one marked, an optional count on the right. A tap outside closes it. Put it where it can cover the view (z above the rest).
Item {
    id: menu
    property Item anchorItem: null
    property bool alignRight: false
    // [[{key, label, count?}]]
    property var groups: []
    property string current: ""
    property bool open: false
    signal picked(string key)

    anchors.fill: parent
    visible: open
    z: 100

    function show(item) {
        anchorItem = item
        var p = item.mapToItem(menu, 0, item.height + Theme.px(8))
        box.x = Math.max(0, Math.min(menu.width - box.width, alignRight ? p.x + item.width - box.width : p.x))
        box.y = p.y
        open = true
    }

    MouseArea { anchors.fill: parent; onClicked: menu.open = false }
    Rectangle {
        id: box
        objectName: "menu-box"
        width: Theme.px(300)
        height: column.implicitHeight + Theme.px(16)
        radius: Theme.px(12)
        border.color: Theme.ink; border.width: Theme.px(2)
        color: Theme.paper
        MouseArea { anchors.fill: parent }    // a tap between items does not close the menu
        Column {
            id: column
            x: Theme.px(12); y: Theme.px(8)
            width: box.width - Theme.px(24)
            Repeater {
                model: menu.groups
                delegate: Column {
                    width: column.width
                    property int group: index
                    Rectangle { visible: group > 0; width: parent.width; height: Theme.px(1); color: Theme.rule }
                    Repeater {
                        model: modelData
                        delegate: Item {
                            objectName: "menu-" + modelData.key
                            width: column.width
                            height: Theme.px(Theme.touch)
                            Rectangle {
                                visible: modelData.key === menu.current
                                width: Theme.px(10); height: width; radius: width / 2; color: Theme.ink
                                x: Theme.px(6); anchors.verticalCenter: parent.verticalCenter
                            }
                            Label {
                                id: itemLabel
                                x: Theme.px(28)
                                text: modelData.label; size: 18; bold: modelData.key === menu.current
                                anchors.verticalCenter: parent.verticalCenter
                            }
                            Label {
                                visible: modelData.count !== undefined
                                text: modelData.count === undefined ? "" : modelData.count
                                size: 16; muted: true
                                anchors.right: parent.right; anchors.rightMargin: Theme.px(6); anchors.verticalCenter: parent.verticalCenter
                            }
                            MouseArea { anchors.fill: parent; onClicked: { menu.open = false; menu.picked(modelData.key) } }
                        }
                    }
                }
            }
        }
    }
}
