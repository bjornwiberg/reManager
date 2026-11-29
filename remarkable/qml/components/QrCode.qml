import QtQuick
import "../js/qr.mjs" as Qr

// A QR code for text (a link), drawn module by module with a quiet zone of four modules.
Canvas {
    id: code
    property string text: ""
    property string error: ""
    property var matrix: null
    width: Theme.px(300)
    height: width
    onTextChanged: { encodeText(); requestPaint() }
    Component.onCompleted: encodeText()

    function encodeText() {
        try {
            matrix = text ? Qr.encode(text) : null
            error = ""
        } catch (e) {
            matrix = null
            error = e.message
        }
    }

    onPaint: {
        var ctx = getContext("2d")
        ctx.reset()
        ctx.fillStyle = "#ffffff"
        ctx.fillRect(0, 0, width, height)
        if (!matrix)
            return
        var cells = matrix.size + 8
        var cell = Math.floor(width / cells)
        var offset = Math.floor((width - cell * matrix.size) / 2)
        ctx.fillStyle = "#000000"
        for (var y = 0; y < matrix.size; y++)
            for (var x = 0; x < matrix.size; x++)
                if (matrix.modules[y][x])
                    ctx.fillRect(offset + x * cell, offset + y * cell, cell, cell)
    }
}
