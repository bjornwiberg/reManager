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
export {
  compareVersions
};
