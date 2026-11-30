import QtQuick

// A stroke icon from the mockups' 24 x 24 set, drawn with Canvas so it needs neither QtSvg nor QtQuick.Shapes on the tablet.
Canvas {
    id: icon
    property string name: ""
    property real size: 22
    property color color: Theme.ink
    property real stroke: 2
    property bool filled: false
    width: Theme.px(size)
    height: Theme.px(size)
    antialiasing: true

    readonly property var paths: ({
        "close": ["M6 6L18 18", "M18 6L6 18"],
        "search": ["M18 11A7 7 0 1 1 4 11A7 7 0 1 1 18 11Z", "M16.5 16.5L21 21"],
        "refresh": ["M20 11a8 8 0 0 0-14.3-4.9L4 8", "M4 3L4 8L9 8", "M4 13a8 8 0 0 0 14.3 4.9L20 16", "M20 21L20 16L15 16"],
        "plus": ["M12 5L12 19", "M5 12L19 12"],
        "check": ["M4 12L10 18L20 6"],
        "trash": ["M4 7L20 7", "M9 7V4h6v3", "M6 7l1 13h10l1-13"],
        "star": ["M12 3L14.8 9L21 9.6L16.2 13.8L17.6 20L12 16.8L6.4 20L7.8 13.8L3 9.6L9.2 9Z"],
        "back": ["M15 5L8 12L15 19"],
        "next": ["M9 5L16 12L9 19"],
        "down": ["M6 9L12 15L18 9"],
        "download": ["M12 4L12 15", "M7 10L12 15L17 10", "M5 20L19 20"],
        "clock": ["M21 12A9 9 0 1 1 3 12A9 9 0 1 1 21 12Z", "M12 7L12 12L15 14"],
        "upgrade": ["M12 20L12 5", "M6 11L12 5L18 11"],
        "qr": ["M3 3h7v7h-7Z", "M14 3h7v7h-7Z", "M3 14h7v7h-7Z", "M14 14L14 21", "M17.5 14L21 14", "M17.5 17.5L21 21"],
        "heart": ["M12 20s-7-4.5-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.5-7 10-7 10z"],
        "stop": ["M6 6h12v12h-12Z"],
        "warning": ["M12 3L22 20L2 20Z", "M12 10L12 14", "M12 17L12 17.5"],
        "list": ["M4 6L20 6", "M4 12L20 12", "M4 18L20 18"],
        "grid": ["M4 4h7v7h-7Z", "M13 4h7v7h-7Z", "M4 13h7v7h-7Z", "M13 13h7v7h-7Z"],
        "package": ["M12 3L20 7.5L20 16.5L12 21L4 16.5L4 7.5Z", "M4 7.5L12 12L20 7.5", "M12 12L12 21"]
    })

    onNameChanged: requestPaint()
    onColorChanged: requestPaint()
    onFilledChanged: requestPaint()
    onWidthChanged: requestPaint()

    onPaint: {
        var ctx = getContext("2d")
        ctx.reset()
        var list = paths[name]
        if (!list)
            return
        ctx.scale(width / 24, height / 24)
        ctx.lineWidth = stroke
        ctx.lineCap = "round"
        ctx.lineJoin = "round"
        ctx.strokeStyle = color
        ctx.fillStyle = color
        for (var i = 0; i < list.length; i++) {
            ctx.beginPath()
            ctx.path = list[i]
            if (filled)
                ctx.fill()
            ctx.stroke()
        }
    }
}
