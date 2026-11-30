import QtQuick

// A dashed rounded frame: marks a mod staged for removal, where a solid frame marks one staged to be added or upgraded, so the two
// tell apart in black and white. Drawn by hand (dashes along the edges, solid corners), as Canvas dash support differs between Qt builds.
Canvas {
    id: frame
    property real radius: Theme.px(10)
    property real lineWidth: Theme.px(2.5)
    property real dash: Theme.px(10)
    property real gap: Theme.px(7)
    property color color: Theme.ink
    onWidthChanged: requestPaint()
    onHeightChanged: requestPaint()
    onVisibleChanged: if (visible) requestPaint()

    function dashed(ctx, x1, y1, x2, y2) {
        var len = Math.sqrt((x2 - x1) * (x2 - x1) + (y2 - y1) * (y2 - y1))
        if (len <= 0) return
        var dx = (x2 - x1) / len, dy = (y2 - y1) / len
        for (var d = 0; d < len; d += frame.dash + frame.gap) {
            var e = Math.min(d + frame.dash, len)
            ctx.moveTo(x1 + dx * d, y1 + dy * d)
            ctx.lineTo(x1 + dx * e, y1 + dy * e)
        }
    }
    onPaint: {
        var ctx = getContext("2d")
        ctx.reset()
        var h = lineWidth / 2, r = Math.min(radius, width / 2, height / 2), w = width - h, b = height - h
        ctx.lineWidth = lineWidth
        ctx.strokeStyle = color
        ctx.beginPath()
        dashed(ctx, h + r, h, w - r, h)
        dashed(ctx, w, h + r, w, b - r)
        dashed(ctx, w - r, b, h + r, b)
        dashed(ctx, h, b - r, h, h + r)
        ctx.stroke()
        ctx.beginPath(); ctx.arc(w - r, h + r, r, -Math.PI / 2, 0); ctx.stroke()
        ctx.beginPath(); ctx.arc(w - r, b - r, r, 0, Math.PI / 2); ctx.stroke()
        ctx.beginPath(); ctx.arc(h + r, b - r, r, Math.PI / 2, Math.PI); ctx.stroke()
        ctx.beginPath(); ctx.arc(h + r, h + r, r, Math.PI, Math.PI * 1.5); ctx.stroke()
    }
}
