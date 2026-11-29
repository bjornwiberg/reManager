import QtQuick

// Text at a mockup size (size, in the mockups' px), in ink unless muted.
Text {
    property real size: 17
    property bool muted: false
    property bool bold: false
    color: muted ? Theme.muted : Theme.ink
    font.pixelSize: Theme.px(size)
    font.weight: bold ? Font.Bold : Font.Normal
    wrapMode: Text.WordWrap
    textFormat: Text.PlainText
}
