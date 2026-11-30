import QtQuick

// A developer (the desktop's DeveloperCard): name, how many mods and their downloads, and Follow. Following adds a developer's new mods
// to "From developers you follow" at the top of Overview. wide: the All developers layout, with Follow beside the name.
Rectangle {
    id: card
    property string name: ""
    property int mods: 0
    property string downloads: ""
    property bool following: false
    property bool wide: false
    signal opened()
    signal followToggled()

    objectName: "developer-" + name
    implicitHeight: wide ? Theme.px(128) : Theme.px(168)
    radius: Theme.px(12)
    border.color: Theme.ink; border.width: Theme.px(1.5)
    color: Theme.paper

    MouseArea { anchors.fill: parent; onClicked: card.opened() }
    Item {
        anchors.fill: parent
        anchors.margins: Theme.px(16)
        Label {
            id: title
            text: card.name; size: 18; bold: true
            width: parent.width - (card.wide ? follow.width + Theme.px(12) : 0); elide: Text.ElideRight; wrapMode: Text.NoWrap
            anchors.verticalCenter: card.wide ? follow.verticalCenter : undefined
        }
        Item {
            id: stats
            anchors.top: card.wide ? follow.bottom : title.bottom; anchors.topMargin: Theme.px(10)
            width: parent.width; height: Theme.px(22)
            Row {
                spacing: Theme.px(6)
                Icon { name: "package"; size: 15; color: Theme.muted; anchors.verticalCenter: parent.verticalCenter }
                Label { text: card.mods; size: 15; muted: true }
            }
            Row {
                anchors.right: parent.right
                spacing: Theme.px(6)
                Icon { name: "download"; size: 15; color: Theme.muted; anchors.verticalCenter: parent.verticalCenter }
                Label { text: card.downloads; size: 15; muted: true }
            }
        }
        Button {
            id: follow
            objectName: "follow-" + card.name
            x: card.wide ? parent.width - width : 0
            y: card.wide ? 0 : parent.height - height
            width: card.wide ? Theme.px(130) : parent.width
            text: card.following ? "Following" : "Follow"
            primary: card.following
            textSize: 16
            onClicked: card.followToggled()
        }
    }
}
