// frontend/src/lib/version.ts
var SUFFIX_RANK = {
  alpha: 0,
  beta: 1,
  pre: 2,
  rc: 3,
  cvs: 5,
  svn: 6,
  git: 7,
  hg: 8,
  p: 9
};
var NO_SUFFIX = 4;
function leadingInt(s) {
  const digits = s.match(/^\d+/);
  return digits ? parseInt(digits[0], 10) : 0;
}
function parse(raw) {
  const parsed = { numbers: [], letter: 0, suffixes: [], revision: 0 };
  let v = raw.replace(/^v/, "");
  const revision = v.match(/-r(\d+)$/);
  if (revision) {
    parsed.revision = parseInt(revision[1], 10);
    v = v.slice(0, revision.index);
  } else {
    v = v.replace(/-/g, ".");
  }
  let head = v;
  const underscore = v.indexOf("_");
  if (underscore >= 0) {
    head = v.slice(0, underscore);
    for (const part of v.slice(underscore + 1).split("_")) {
      const name = part.replace(/\d+$/, "");
      parsed.suffixes.push({
        rank: name in SUFFIX_RANK ? SUFFIX_RANK[name] : NO_SUFFIX,
        number: leadingInt(part.slice(name.length))
      });
    }
  }
  for (const part of head.split(".")) {
    const digits = part.replace(/[a-z]+$/, "");
    parsed.numbers.push(leadingInt(digits));
    if (digits.length < part.length) parsed.letter = part.charCodeAt(digits.length);
  }
  return parsed;
}
function sign(n) {
  return n > 0 ? 1 : n < 0 ? -1 : 0;
}
function compareVersions(a, b) {
  var _a, _b, _c, _d;
  const pa = parse(a);
  const pb = parse(b);
  for (let i = 0; i < Math.max(pa.numbers.length, pb.numbers.length); i++) {
    const c = sign(((_a = pa.numbers[i]) != null ? _a : 0) - ((_b = pb.numbers[i]) != null ? _b : 0));
    if (c) return c;
  }
  const letter = sign(pa.letter - pb.letter);
  if (letter) return letter;
  for (let i = 0; i < Math.max(pa.suffixes.length, pb.suffixes.length); i++) {
    const as = (_c = pa.suffixes[i]) != null ? _c : { rank: NO_SUFFIX, number: 0 };
    const bs = (_d = pb.suffixes[i]) != null ? _d : { rank: NO_SUFFIX, number: 0 };
    const rank = sign(as.rank - bs.rank);
    if (rank) return rank;
    const number = sign(as.number - bs.number);
    if (number) return number;
  }
  return sign(pa.revision - pb.revision);
}

// frontend/src/lib/format.ts
function formatCount(n) {
  if (!n) return "0";
  return n >= 1e3 ? (n / 1e3).toFixed(1).replace(/\.0$/, "") + "k" : String(n);
}
function formatBytes(bytes) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}
var BYTE_SCALES = [
  { limit: 1024, divisor: 1, unit: "B", digits: 0 },
  { limit: 1024 * 1024, divisor: 1024, unit: "KB", digits: 1 },
  { limit: 1024 * 1024 * 1024, divisor: 1024 * 1024, unit: "MB", digits: 1 },
  { limit: Infinity, divisor: 1024 * 1024 * 1024, unit: "GB", digits: 2 }
];
function formatBytesPair(done, total) {
  var _a;
  const scale = (_a = BYTE_SCALES.find((candidate) => total < candidate.limit)) != null ? _a : BYTE_SCALES[BYTE_SCALES.length - 1];
  const left = (done / scale.divisor).toFixed(scale.digits);
  const right = (total / scale.divisor).toFixed(scale.digits);
  return `${left} / ${right} ${scale.unit}`;
}
function formatDuration(seconds) {
  if (!isFinite(seconds) || seconds <= 0) return "";
  if (seconds < 60) return `${Math.round(seconds)}s`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m ${Math.round(seconds % 60)}s`;
  return `${Math.floor(minutes / 60)}h ${minutes % 60}m`;
}
function formatDate(ts) {
  const date = new Date(ts * 1e3);
  const now = /* @__PURE__ */ new Date();
  const isToday = date.getFullYear() === now.getFullYear() && date.getMonth() === now.getMonth() && date.getDate() === now.getDate();
  if (isToday) {
    return date.toLocaleTimeString(void 0, { hour: "numeric", minute: "2-digit" });
  }
  return date.toLocaleDateString(void 0, { month: "short", day: "numeric", year: "numeric" });
}
function relativeTime(seconds) {
  if (!seconds) return "never";
  const mins = Math.floor((Date.now() - seconds * 1e3) / 6e4);
  if (mins < 1) return "just now";
  if (mins < 60) return `${mins}m ago`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.floor(hours / 24);
  if (days < 7) return `${days}d ago`;
  const weeks = Math.floor(days / 7);
  if (weeks < 5) return `${weeks}w ago`;
  const months = Math.floor(days / 30);
  if (months < 12) return `${months}mo ago`;
  return `${Math.floor(months / 12)}y ago`;
}
function formatDateFull(ts) {
  return new Date(ts * 1e3).toLocaleDateString(void 0, {
    month: "short",
    day: "numeric",
    year: "numeric",
    hour: "numeric",
    minute: "2-digit"
  });
}
function releaseBefore(exclusiveBound) {
  const parts = exclusiveBound.split(".");
  const last = Number(parts[parts.length - 1]);
  if (!Number.isInteger(last) || last <= 0) return null;
  return [...parts.slice(0, -1), String(last - 1)].join(".");
}
function osRangeText(min, exclusiveMax) {
  const max = exclusiveMax ? releaseBefore(exclusiveMax) : null;
  if (min && exclusiveMax) {
    if (!max) return `\u2265 ${min}, < ${exclusiveMax}`;
    return compareVersions(min, max) === 0 ? min : `${min} \u2013 ${max}`;
  }
  if (min) return `${min}+`;
  if (exclusiveMax) return max ? `\u2264 ${max}` : `< ${exclusiveMax}`;
  return null;
}
function formatOsRange(p) {
  if (p.osConstraints && p.osConstraints.length > 0) {
    const minC = p.osConstraints.find((c) => c.operator === ">=");
    const maxC = p.osConstraints.find((c) => c.operator === "<");
    const exactC = p.osConstraints.find((c) => c.operator === "=");
    if (exactC) return exactC.version;
    if (minC || maxC) return osRangeText(minC == null ? void 0 : minC.version, maxC == null ? void 0 : maxC.version);
  }
  return osRangeText(p.osMin, p.osMax);
}
function incompatibleReasonLabel(p) {
  if (p.incompatibleReason === "device") return "Other models";
  const range = formatOsRange(p);
  return range ? `Needs OS ${range}` : "Other OS";
}
var STOCK_LAUNCHER = "none";
function launcherSelected(name) {
  return name !== "" && name !== STOCK_LAUNCHER;
}
export {
  formatBytes,
  formatBytesPair,
  formatCount,
  formatDate,
  formatDateFull,
  formatDuration,
  formatOsRange,
  incompatibleReasonLabel,
  launcherSelected,
  relativeTime
};
