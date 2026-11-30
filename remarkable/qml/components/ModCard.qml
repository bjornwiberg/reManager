import QtQuick

// A mod as a card (the desktop's PackageCard, variant grid): name, category, star and action, two lines of description, then the
// author, downloads and age. The same names as ModRow for its parts (mod-, star-, action-, staged-…), so views and tests treat both alike.
Rectangle {
    id: card
    property string name: ""
    property string category: ""
    property string description: ""
    property string author: ""
    property string downloads: ""
    property string age: ""
    property bool starred: false
    property string action: "add"
    property string reason: ""
    signal opened()
    signal starToggled()
    signal actionClicked()

    objectName: "mod-" + name
    // In landscape a line of description less, so a row of cards fits on the shortest screen (the Move on its side).
    implicitHeight: Theme.px(Theme.landscape ? 176 : 206)
    radius: Theme.px(12)
    border.color: Theme.ink; border.width: Theme.px(1.5)
    color: Theme.paper

    MouseArea { anchors.fill: parent; onClicked: card.opened() }
    // A staged change is framed twice (the desktop colours it green; e-ink has the border): solid to be added or upgraded, dashed to be
    // removed.
    Rectangle {
        objectName: "staged-frame"
        visible: actions.staged && card.action !== "removing"
        anchors.fill: parent; anchors.margins: Theme.px(5)
        radius: Theme.px(8); color: "transparent"
        border.color: Theme.ink; border.width: Theme.px(2.5)
    }
    DashedFrame {
        objectName: "removing-frame"
        visible: card.action === "removing"
        anchors.fill: parent; anchors.margins: Theme.px(5)
        radius: Theme.px(8)
    }
    // A mod that does not suit the tablet is dimmed, its reason beside the star.
    Item {
        anchors.fill: parent
        opacity: card.action === "incompatible" ? 0.55 : 1
        anchors.margins: Theme.px(18)
        Label {
            id: title
            text: card.name; size: 19; bold: true
            width: parent.width - actions.width - Theme.px(10); elide: Text.ElideRight; wrapMode: Text.NoWrap
        }
        ModActions {
            id: actions
            anchors.right: parent.right
            y: -Theme.px(4)
            name: card.name; action: card.action; starred: card.starred; reason: card.reason
            onStarToggled: card.starToggled()
            onActionClicked: card.actionClicked()
        }
        Rectangle {
            id: badge
            visible: card.category !== ""
            anchors.top: title.bottom; anchors.topMargin: Theme.px(8)
            width: badgeText.implicitWidth + Theme.px(20); height: badgeText.implicitHeight + Theme.px(6)
            radius: Theme.px(10); border.color: Theme.ink; border.width: Theme.px(1.2)
            Label { id: badgeText; anchors.centerIn: parent; text: card.category; size: 14; bold: true }
        }
        Label {
            anchors.top: badge.visible ? badge.bottom : title.bottom; anchors.topMargin: Theme.px(10)
            width: parent.width
            text: card.description; size: 16; color: Theme.body
            maximumLineCount: Theme.landscape ? 1 : 2; elide: Text.ElideRight
        }
        Rectangle { anchors.bottom: footer.top; anchors.bottomMargin: Theme.px(12); width: parent.width; height: Theme.px(1); color: Theme.rule }
        Item {
            id: footer
            anchors.bottom: parent.bottom
            width: parent.width
            height: authorLabel.implicitHeight
            Label { id: authorLabel; text: card.author; size: 15; muted: true; width: parent.width - stats.width - Theme.px(12); elide: Text.ElideRight; wrapMode: Text.NoWrap }
            Row {
                id: stats
                anchors.right: parent.right
                spacing: Theme.px(6)
                Icon { name: "download"; size: 15; color: Theme.muted; anchors.verticalCenter: parent.verticalCenter }
                Label { text: card.downloads; size: 15; muted: true }
                Item { width: Theme.px(8); height: 1 }
                Icon { name: "clock"; size: 15; color: Theme.muted; anchors.verticalCenter: parent.verticalCenter }
                Label { text: card.age; size: 15; muted: true }
            }
        }
    }
}
