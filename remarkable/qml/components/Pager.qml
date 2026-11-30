import QtQuick

// Paging instead of scrolling: previous, "Page 2 of 5", next. page counts from 0.
Row {
    id: pager
    property int page: 0
    property int pages: 1
    property string noun: "Page"
    signal moved(int page)
    visible: pages > 1
    // Every page turn clears the panel's ghosting, whoever handles moved.
    onMoved: Eink.clear("page")
    spacing: Theme.px(10)

    IconButton {
        objectName: "pager-previous"
        icon: "back"; name: "Previous page"; side: Theme.touch
        enabled: pager.page > 0
        onClicked: pager.moved(pager.page - 1)
    }
    Text {
        objectName: "pager-label"
        text: pager.noun + " " + (pager.page + 1) + " of " + pager.pages
        color: Theme.muted
        font.pixelSize: Theme.px(15)
        anchors.verticalCenter: parent.verticalCenter
    }
    IconButton {
        objectName: "pager-next"
        icon: "next"; name: "Next page"; side: Theme.touch
        enabled: pager.page < pager.pages - 1
        onClicked: pager.moved(pager.page + 1)
    }
}
