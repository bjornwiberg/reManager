import QtQuick
import QtTest
import "../qml/js/markdown.mjs" as Markdown

TestCase {
    name: "Markdown"

    function test_headingsParagraphsListsAndCode() {
        var blocks = Markdown.toBlocks("# AppLoad\n\nRun apps\non the tablet.\n\n## Install\n\n- one\n- two\n1. first\n\n```sh\nvellum add appload\n```\n")
        compare(blocks.length, 6)
        compare(blocks[0], { kind: "heading", level: 1, text: "AppLoad", links: [] })
        compare(blocks[1].kind, "paragraph")
        compare(blocks[1].text, "Run apps on the tablet.")
        compare(blocks[2].text, "Install")
        compare(blocks[3].kind, "list")
        compare(blocks[3].items, ["one", "two"])
        compare(blocks[4].items, ["first"])
        compare(blocks[5], { kind: "code", text: "vellum add appload", links: [] })
    }

    // Links become their text, kept aside for the QR code; images and badges become their alt text.
    function test_linksAndImages() {
        var blocks = Markdown.toBlocks("See [the repo](https://github.com/x/y) and ![screenshot of the menu](shot.png).\n\n[![build](https://ci/badge.svg)](https://ci) [![MIT](m.svg)](l)")
        compare(blocks[0].text, "See the repo and [screenshot of the menu].")
        compare(blocks[0].links, [{ text: "the repo", url: "https://github.com/x/y" }])
        compare(blocks[1].text, "[build] [MIT]")
        compare(blocks[1].links.length, 2)
    }

    function test_htmlAndEmphasisAreStripped() {
        var blocks = Markdown.toBlocks("<p align=\"center\"><img src=\"a.png\" alt=\"Logo\"></p>\n\nThis is **bold**, _italic_ and `code`.\n\n<!-- a comment -->")
        compare(blocks.length, 2)
        compare(blocks[0].text, "[Logo]")
        compare(blocks[1].text, "This is bold, italic and code.")
    }

    function test_bareUrlsAreLinks() {
        var blocks = Markdown.toBlocks("Docs at https://example.com/docs.")
        compare(blocks[0].links, [{ text: "https://example.com/docs", url: "https://example.com/docs" }])
    }

    function test_paginateKeepsBlocksWhole() {
        var blocks = [{ kind: "paragraph", text: "a".repeat(300), links: [] }, { kind: "paragraph", text: "b".repeat(300), links: [] },
                      { kind: "paragraph", text: "c".repeat(300), links: [] }]
        var pages = Markdown.paginate(blocks, 700)
        compare(pages.length, 2)
        compare(pages[0].length, 2)
        compare(pages[1].length, 1)
        compare(Markdown.paginate([], 700), [[]])
    }
}
