// Catalog views for the tablet: what Discover's Overview, All, Starred and category lists show. Sorting and search relevance come from the
// desktop's frontend/src/lib/search.ts (generated into lib/search.mjs); labels follow components/mods/CategoryChips.tsx.
import { comparatorFor, relevance } from "../lib/search.mjs"

const ACRONYMS = ["ui", "os"]

export function categoryLabel(slug) {
    return slug.split("-").map(function (word) {
        return ACRONYMS.indexOf(word) >= 0 ? word.toUpperCase() : word.charAt(0).toUpperCase() + word.slice(1)
    }).join(" ")
}

// listed is what Discover lists: not hidden.
export function listed(packages) {
    return (packages || []).filter(function (p) { return !p.hidden })
}

// categories returns [{slug, label, count}], most mods first, then by name.
export function categories(packages) {
    var counts = {}
    listed(packages).forEach(function (p) {
        (p.categories || []).forEach(function (c) { counts[c] = (counts[c] || 0) + 1 })
    })
    return Object.keys(counts).map(function (slug) { return { slug: slug, label: categoryLabel(slug), count: counts[slug] } })
        .sort(function (a, b) { return b.count - a.count || a.label.localeCompare(b.label) })
}

// select filters and orders the catalog. opts: { query, category ("" for all), starred ([names] or null), sort (a search.mjs key) }.
// A query orders by relevance, as the desktop's search does.
export function select(packages, opts) {
    var query = (opts.query || "").trim()
    var out = listed(packages)
    if (opts.category)
        out = out.filter(function (p) { return (p.categories || []).indexOf(opts.category) >= 0 })
    if (opts.starred)
        out = out.filter(function (p) { return opts.starred.indexOf(p.name) >= 0 })
    if (query) {
        var q = query.toLowerCase()
        var scored = out.map(function (p) { return { p: p, score: relevance(p, q) } }).filter(function (s) { return s.score > 0 })
        scored.sort(function (a, b) { return b.score - a.score || a.p.name.localeCompare(b.p.name) })
        return scored.map(function (s) { return s.p })
    }
    return out.slice().sort(comparatorFor(opts.sort || "popular"))
}

// overview is Discover's first page: a few mods for each of Popular, New and Updated, as the desktop's shelves.
export function overview(packages, perSection) {
    var n = perSection || 4
    return [
        { key: "popular", title: "Popular", items: select(packages, { sort: "popular" }).slice(0, n) },
        { key: "added", title: "New", items: select(packages, { sort: "added" }).slice(0, n) },
        { key: "recent", title: "Updated", items: select(packages, { sort: "recent" }).slice(0, n) },
    ]
}

function seconds(iso) {
    var t = Date.parse(iso || "")
    return isNaN(t) ? 0 : Math.floor(t / 1000)
}

export function releasedSeconds(pkg) {
    return seconds(pkg.released)
}

export function page(items, index, perPage) {
    var size = Math.max(1, perPage)
    var pages = Math.max(1, Math.ceil(items.length / size))
    var i = Math.min(Math.max(0, index), pages - 1)
    return { items: items.slice(i * size, (i + 1) * size), page: i, pages: pages }
}
