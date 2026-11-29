// QR codes for links: the tablet has no browser, so a link is shown as a code to scan with a phone. Byte mode, error correction level M,
// versions 1 to 10 (up to 213 bytes, plenty for a URL), per ISO/IEC 18004. Structure follows Project Nayuki's QR Code generator.
//
// encode(text) returns { size, modules } with modules[y][x] true for dark, or throws for text too long.

// Level M, versions 1-10: error correction codewords per block, and the number of blocks.
const ECC_PER_BLOCK = [0, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26]
const BLOCKS = [0, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5]
const MAX_VERSION = 10
const FORMAT_LEVEL_M = 0

function utf8(text) {
    var out = []
    for (var i = 0; i < text.length; i++) {
        var c = text.charCodeAt(i)
        if (c >= 0xD800 && c <= 0xDBFF && i + 1 < text.length) {
            var d = text.charCodeAt(i + 1)
            if (d >= 0xDC00 && d <= 0xDFFF) {
                c = 0x10000 + ((c - 0xD800) << 10) + (d - 0xDC00)
                i++
            }
        }
        if (c < 0x80) out.push(c)
        else if (c < 0x800) out.push(0xC0 | (c >> 6), 0x80 | (c & 63))
        else if (c < 0x10000) out.push(0xE0 | (c >> 12), 0x80 | ((c >> 6) & 63), 0x80 | (c & 63))
        else out.push(0xF0 | (c >> 18), 0x80 | ((c >> 12) & 63), 0x80 | ((c >> 6) & 63), 0x80 | (c & 63))
    }
    return out
}

function rawDataModules(ver) {
    var result = (16 * ver + 128) * ver + 64
    if (ver >= 2) {
        var numAlign = Math.floor(ver / 7) + 2
        result -= (25 * numAlign - 10) * numAlign - 55
        if (ver >= 7)
            result -= 36
    }
    return result
}

function dataCodewords(ver) {
    return Math.floor(rawDataModules(ver) / 8) - ECC_PER_BLOCK[ver] * BLOCKS[ver]
}

function countBits(ver) {
    return ver < 10 ? 8 : 16
}

// capacity is the most bytes a version holds in byte mode.
export function capacity(ver) {
    return Math.floor((dataCodewords(ver) * 8 - 4 - countBits(ver)) / 8)
}

function gfMultiply(x, y) {
    var z = 0
    for (var i = 7; i >= 0; i--) {
        z = (z << 1) ^ ((z >>> 7) * 0x11D)
        z ^= ((y >>> i) & 1) * x
    }
    return z & 0xFF
}

function rsDivisor(degree) {
    var result = []
    for (var i = 0; i < degree - 1; i++) result.push(0)
    result.push(1)
    var root = 1
    for (var k = 0; k < degree; k++) {
        for (var j = 0; j < result.length; j++) {
            result[j] = gfMultiply(result[j], root)
            if (j + 1 < result.length)
                result[j] ^= result[j + 1]
        }
        root = gfMultiply(root, 0x02)
    }
    return result
}

function rsRemainder(data, divisor) {
    var result = divisor.map(function () { return 0 })
    data.forEach(function (b) {
        var factor = b ^ result.shift()
        result.push(0)
        divisor.forEach(function (coef, i) { result[i] ^= gfMultiply(coef, factor) })
    })
    return result
}

function bit(x, i) {
    return ((x >>> i) & 1) !== 0
}

function alignmentPositions(ver, size) {
    if (ver === 1)
        return []
    var numAlign = Math.floor(ver / 7) + 2
    var step = Math.ceil((ver * 4 + 4) / (numAlign * 2 - 2)) * 2
    var result = [6]
    for (var pos = size - 7; result.length < numAlign; pos -= step)
        result.splice(1, 0, pos)
    return result
}

function codewords(bytes, ver) {
    var bits = []
    var push = function (value, length) { for (var i = length - 1; i >= 0; i--) bits.push((value >>> i) & 1) }
    push(4, 4)
    push(bytes.length, countBits(ver))
    bytes.forEach(function (b) { push(b, 8) })
    var capacityBits = dataCodewords(ver) * 8
    push(0, Math.min(4, capacityBits - bits.length))
    push(0, (8 - bits.length % 8) % 8)
    var data = []
    for (var i = 0; i < bits.length; i += 8) {
        var v = 0
        for (var j = 0; j < 8; j++) v = (v << 1) | bits[i + j]
        data.push(v)
    }
    for (var pad = 0xEC; data.length < dataCodewords(ver); pad ^= 0xEC ^ 0x11)
        data.push(pad)

    var numBlocks = BLOCKS[ver]
    var eccLen = ECC_PER_BLOCK[ver]
    var raw = Math.floor(rawDataModules(ver) / 8)
    var numShort = numBlocks - raw % numBlocks
    var shortLen = Math.floor(raw / numBlocks)
    var divisor = rsDivisor(eccLen)
    var blocks = []
    for (var b = 0, k = 0; b < numBlocks; b++) {
        var dat = data.slice(k, k + shortLen - eccLen + (b < numShort ? 0 : 1))
        k += dat.length
        var ecc = rsRemainder(dat, divisor)
        if (b < numShort)
            dat.push(0)
        blocks.push(dat.concat(ecc))
    }
    var result = []
    for (var i2 = 0; i2 < blocks[0].length; i2++) {
        for (var b2 = 0; b2 < blocks.length; b2++) {
            if (i2 !== shortLen - eccLen || b2 >= numShort)
                result.push(blocks[b2][i2])
        }
    }
    return result
}

function makeGrid(size, value) {
    var g = []
    for (var y = 0; y < size; y++) {
        var row = []
        for (var x = 0; x < size; x++) row.push(value)
        g.push(row)
    }
    return g
}

function Matrix(ver) {
    this.ver = ver
    this.size = ver * 4 + 17
    this.modules = makeGrid(this.size, false)
    this.isFunction = makeGrid(this.size, false)
}

Matrix.prototype.set = function (x, y, dark) {
    this.modules[y][x] = dark
    this.isFunction[y][x] = true
}

Matrix.prototype.drawFunctionPatterns = function () {
    var size = this.size, i, dx, dy
    for (i = 0; i < size; i++) {
        this.set(6, i, i % 2 === 0)
        this.set(i, 6, i % 2 === 0)
    }
    var finder = function (m, cx, cy) {
        for (dy = -4; dy <= 4; dy++) {
            for (dx = -4; dx <= 4; dx++) {
                var dist = Math.max(Math.abs(dx), Math.abs(dy))
                var x = cx + dx, y = cy + dy
                if (x >= 0 && x < size && y >= 0 && y < size)
                    m.set(x, y, dist !== 2 && dist !== 4)
            }
        }
    }
    finder(this, 3, 3)
    finder(this, size - 4, 3)
    finder(this, 3, size - 4)
    var align = alignmentPositions(this.ver, size)
    var n = align.length
    for (var a = 0; a < n; a++) {
        for (var b = 0; b < n; b++) {
            if ((a === 0 && b === 0) || (a === 0 && b === n - 1) || (a === n - 1 && b === 0))
                continue
            for (dy = -2; dy <= 2; dy++)
                for (dx = -2; dx <= 2; dx++)
                    this.set(align[a] + dx, align[b] + dy, Math.max(Math.abs(dx), Math.abs(dy)) !== 1)
        }
    }
    this.drawFormatBits(0)
    this.drawVersion()
}

Matrix.prototype.drawFormatBits = function (mask) {
    var size = this.size
    var data = (FORMAT_LEVEL_M << 3) | mask
    var rem = data
    for (var i = 0; i < 10; i++)
        rem = (rem << 1) ^ ((rem >>> 9) * 0x537)
    var bits = ((data << 10) | rem) ^ 0x5412
    for (i = 0; i <= 5; i++) this.set(8, i, bit(bits, i))
    this.set(8, 7, bit(bits, 6))
    this.set(8, 8, bit(bits, 7))
    this.set(7, 8, bit(bits, 8))
    for (i = 9; i < 15; i++) this.set(14 - i, 8, bit(bits, i))
    for (i = 0; i < 8; i++) this.set(size - 1 - i, 8, bit(bits, i))
    for (i = 8; i < 15; i++) this.set(8, size - 15 + i, bit(bits, i))
    this.set(8, size - 8, true)
}

Matrix.prototype.drawVersion = function () {
    if (this.ver < 7)
        return
    var rem = this.ver
    for (var i = 0; i < 12; i++)
        rem = (rem << 1) ^ ((rem >>> 11) * 0x1F25)
    var bits = (this.ver << 12) | rem
    for (i = 0; i < 18; i++) {
        var a = this.size - 11 + i % 3, b = Math.floor(i / 3)
        this.set(a, b, bit(bits, i))
        this.set(b, a, bit(bits, i))
    }
}

Matrix.prototype.drawCodewords = function (data) {
    var size = this.size, i = 0
    for (var right = size - 1; right >= 1; right -= 2) {
        if (right === 6)
            right = 5
        for (var vert = 0; vert < size; vert++) {
            for (var j = 0; j < 2; j++) {
                var x = right - j
                var upward = ((right + 1) & 2) === 0
                var y = upward ? size - 1 - vert : vert
                if (!this.isFunction[y][x] && i < data.length * 8) {
                    this.modules[y][x] = bit(data[i >>> 3], 7 - (i & 7))
                    i++
                }
            }
        }
    }
}

function maskBit(mask, x, y) {
    switch (mask) {
    case 0: return (x + y) % 2 === 0
    case 1: return y % 2 === 0
    case 2: return x % 3 === 0
    case 3: return (x + y) % 3 === 0
    case 4: return (Math.floor(x / 3) + Math.floor(y / 2)) % 2 === 0
    case 5: return x * y % 2 + x * y % 3 === 0
    case 6: return (x * y % 2 + x * y % 3) % 2 === 0
    default: return ((x + y) % 2 + x * y % 3) % 2 === 0
    }
}

Matrix.prototype.applyMask = function (mask) {
    for (var y = 0; y < this.size; y++)
        for (var x = 0; x < this.size; x++)
            if (!this.isFunction[y][x] && maskBit(mask, x, y))
                this.modules[y][x] = !this.modules[y][x]
}

// penalty scores a masked matrix by the four rules of the standard; the lowest wins.
Matrix.prototype.penalty = function () {
    var size = this.size, m = this.modules, score = 0, x, y
    var line = function (get) {
        var s = 0
        for (var a = 0; a < size; a++) {
            var run = 1
            for (var b = 1; b < size; b++) {
                if (get(a, b) === get(a, b - 1)) {
                    run++
                    if (run === 5) s += 3
                    else if (run > 5) s++
                } else {
                    run = 1
                }
            }
            for (var c = 0; c + 10 < size + 4; c++) {
                var cell = function (k) { var p = c + k - 4; return p >= 0 && p < size && get(a, p) }
                var core = cell(4) && !cell(5) && cell(6) && cell(7) && cell(8) && !cell(9) && cell(10)
                if (core && ((!cell(0) && !cell(1) && !cell(2) && !cell(3)) || (!cell(11) && !cell(12) && !cell(13) && !cell(14))))
                    s += 40
            }
        }
        return s
    }
    score += line(function (a, b) { return m[a][b] })
    score += line(function (a, b) { return m[b][a] })
    var dark = 0
    for (y = 0; y < size; y++) {
        for (x = 0; x < size; x++) {
            if (m[y][x]) dark++
            if (x + 1 < size && y + 1 < size && m[y][x] === m[y][x + 1] && m[y][x] === m[y + 1][x] && m[y][x] === m[y + 1][x + 1])
                score += 3
        }
    }
    var total = size * size
    score += Math.floor(Math.abs(dark * 20 - total * 10) / total) * 10
    return score
}

export function encode(text) {
    var bytes = utf8(text)
    var ver = 1
    while (ver <= MAX_VERSION && bytes.length > capacity(ver))
        ver++
    if (ver > MAX_VERSION)
        throw new Error("text too long for a QR code: " + bytes.length + " bytes, at most " + capacity(MAX_VERSION))
    var data = codewords(bytes, ver)
    var best = null, bestScore = Infinity
    for (var mask = 0; mask < 8; mask++) {
        var m = new Matrix(ver)
        m.drawFunctionPatterns()
        m.drawCodewords(data)
        m.applyMask(mask)
        m.drawFormatBits(mask)
        var score = m.penalty()
        if (score < bestScore) {
            bestScore = score
            best = m
        }
    }
    return { size: best.size, version: ver, modules: best.modules }
}
