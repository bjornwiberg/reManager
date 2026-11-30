// README text for e-ink: the catalog's Markdown as plain blocks. Headings, paragraphs, lists and code keep their structure; links become
// their text (kept in links, for a QR code); HTML and emphasis markers go. A paragraph of images and badges only becomes an images block,
// shown as pictures (the tablet's Qt loads them, SVG included); an image inside text becomes its alt text in brackets.
//
// toBlocks(markdown, base) returns [{kind: "heading"|"paragraph"|"list"|"code"|"images", level, text, items, links}]; an images block's
// items are [{src, alt, link}], src resolved against base (the README's own URL) when relative.

function cleanInline(text) {
    var links = []
    var out = text
    out = out.replace(/<!--[\s\S]*?-->/g, "")
    out = out.replace(/<img[^>]*alt="([^"]*)"[^>]*>/gi, "[$1]")
    out = out.replace(/<br\s*\/?>/gi, " ")
    out = out.replace(/<[^>]+>/g, "")
    // A badge: an image inside a link.
    out = out.replace(/\[!\[([^\]]*)\]\([^)]*\)\]\(([^)\s]*)[^)]*\)/g, function (m, alt, url) {
        links.push({ text: alt, url: url })
        return "[" + alt + "]"
    })
    out = out.replace(/!\[([^\]]*)\]\([^)]*\)/g, "[$1]")
    out = out.replace(/\[([^\]]+)\]\(([^)\s]*)[^)]*\)/g, function (m, label, url) {
        links.push({ text: label, url: url })
        return label
    })
    out = out.replace(/(^|[\s(])(https?:\/\/[^\s)<>]+[^\s)<>.,;:!?])/g, function (m, lead, url) {
        links.push({ text: url, url: url })
        return lead + url
    })
    out = out.replace(/(\*\*|__)(.+?)\1/g, "$2").replace(/(\*|_)(.+?)\1/g, "$2").replace(/`([^`]+)`/g, "$1")
    out = out.replace(/&nbsp;/g, " ").replace(/&amp;/g, "&").replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&quot;/g, "\"")
    return { text: out.replace(/\s+/g, " ").trim(), links: links }
}

// The images of a paragraph made only of images and badges (Markdown or <img>, linked or not), or null.
var IMAGE_TOKEN = /\[!\[([^\]]*)\]\(([^)\s]*)[^)]*\)\]\(([^)\s]*)[^)]*\)|!\[([^\]]*)\]\(([^)\s]*)[^)]*\)|<a[^>]*href="([^"]*)"[^>]*>\s*<img([^>]*)>\s*<\/a>|<img([^>]*)>/gi
function attr(tag, name) {
    var m = (tag || "").match(new RegExp(name + "=\"([^\"]*)\"", "i"))
    return m ? m[1] : ""
}
function resolve(src, base) {
    if (!src || /^[a-z]+:/i.test(src) || !base) return src
    if (src.charAt(0) === "/") return base.replace(/^(https?:\/\/[^/]+).*$/, "$1") + src
    return base.replace(/[^/]*$/, "") + src.replace(/^\.\//, "")
}
function imagesOnly(text, base) {
    var rest = text.replace(IMAGE_TOKEN, "").replace(/<\/?(p|div|span|a|br)[^>]*>/gi, "").replace(/&nbsp;/g, "").trim()
    if (rest) return null
    var items = [], m
    IMAGE_TOKEN.lastIndex = 0
    while ((m = IMAGE_TOKEN.exec(text)) !== null) {
        if (m[2] !== undefined) items.push({ alt: m[1], src: m[2], link: m[3] })
        else if (m[5] !== undefined) items.push({ alt: m[4], src: m[5], link: "" })
        else if (m[6] !== undefined) items.push({ alt: attr(m[7], "alt"), src: attr(m[7], "src"), link: m[6] })
        else items.push({ alt: attr(m[8], "alt"), src: attr(m[8], "src"), link: "" })
    }
    items = items.filter(function (i) { return i.src }).map(function (i) { return { alt: i.alt, src: resolve(i.src, base), link: i.link } })
    return items.length ? items : null
}

export function toBlocks(markdown, base) {
    var lines = String(markdown || "").replace(/\r\n?/g, "\n").replace(/<!--[\s\S]*?-->/g, "").split("\n")
    var blocks = []
    var paragraph = []
    var list = null

    function flushParagraph() {
        if (!paragraph.length) return
        var images = imagesOnly(paragraph.join(" "), base)
        if (images) {
            blocks.push({ kind: "images", items: images, links: images.filter(function (i) { return i.link }).map(function (i) { return { text: i.alt || i.link, url: i.link } }) })
            paragraph = []
            return
        }
        var c = cleanInline(paragraph.join(" "))
        if (c.text) blocks.push({ kind: "paragraph", text: c.text, links: c.links })
        paragraph = []
    }
    function flushList() {
        if (!list) return
        blocks.push(list)
        list = null
    }

    for (var i = 0; i < lines.length; i++) {
        var line = lines[i]
        var fence = line.match(/^\s*(```|~~~)/)
        if (fence) {
            flushParagraph(); flushList()
            var code = []
            for (i++; i < lines.length && !lines[i].match(/^\s*(```|~~~)/); i++) code.push(lines[i])
            blocks.push({ kind: "code", text: code.join("\n"), links: [] })
            continue
        }
        var heading = line.match(/^\s{0,3}(#{1,6})\s+(.*?)\s*#*\s*$/)
        if (heading) {
            flushParagraph(); flushList()
            var h = cleanInline(heading[2])
            if (h.text) blocks.push({ kind: "heading", level: heading[1].length, text: h.text, links: h.links })
            continue
        }
        var bullet = line.match(/^\s*([-*+]|\d+[.)])\s+(.*)$/)
        if (bullet) {
            flushParagraph()
            var ordered = /\d/.test(bullet[1])
            if (list && list.ordered !== ordered) flushList()
            if (!list) list = { kind: "list", ordered: ordered, items: [], links: [] }
            var item = cleanInline(bullet[2])
            list.items.push(item.text)
            list.links = list.links.concat(item.links)
            continue
        }
        if (!line.trim()) {
            flushParagraph(); flushList()
            continue
        }
        if (list && /^\s{2,}/.test(line)) {
            var more = cleanInline(line)
            list.items[list.items.length - 1] += " " + more.text
            list.links = list.links.concat(more.links)
            continue
        }
        flushList()
        paragraph.push(line)
    }
    flushParagraph(); flushList()
    return blocks.map(function (b) {
        if (b.kind === "list") return { kind: "list", items: b.items, links: b.links }
        return b
    })
}

// paginate splits blocks into pages of about charsPerPage characters, never splitting a block.
export function paginate(blocks, charsPerPage) {
    var pages = [[]]
    var used = 0
    blocks.forEach(function (b) {
        var size = b.kind === "list" ? b.items.join(" ").length + b.items.length * 20 : (b.text || "").length + 40
        if (used > 0 && used + size > charsPerPage) {
            pages.push([])
            used = 0
        }
        pages[pages.length - 1].push(b)
        used += size
    })
    return pages
}
