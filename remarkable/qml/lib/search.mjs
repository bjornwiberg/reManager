// frontend/src/lib/search.ts
var SORT_GROUPS = [["popular", "downloads"], ["added", "recent"], ["name"]];
var SEARCH_SORT_GROUPS = [["relevance"], ...SORT_GROUPS];
var SORT_LABELS = {
  relevance: "Relevance",
  popular: "Popular",
  downloads: "Downloads",
  added: "Newest",
  recent: "Updated",
  name: "A\u2013Z"
};
function statsForSort(key) {
  return {
    dlField: key === "popular" ? "downloads30d" : "downloadsAll",
    timeField: key === "added" ? "firstReleased" : "released"
  };
}
function comparatorFor(key) {
  return (a, b) => {
    switch (key) {
      case "popular":
        return (b.downloads30d || 0) - (a.downloads30d || 0);
      case "downloads":
        return (b.downloadsAll || 0) - (a.downloadsAll || 0);
      case "added":
        return (b.firstReleased || "").localeCompare(a.firstReleased || "");
      case "recent":
        return (b.released || "").localeCompare(a.released || "");
      case "name":
        return a.name.localeCompare(b.name, void 0, { sensitivity: "base" });
    }
  };
}
function relevance(p, q) {
  const name = p.name.toLowerCase();
  const author = (p.upstreamAuthor || "").toLowerCase();
  if (name === q) return 100;
  if (name.startsWith(q)) return 80;
  if (name.includes(q)) return 60;
  if (author === q) return 50;
  if (author.includes(q)) return 40;
  if (p.description.toLowerCase().includes(q)) return 20;
  return 0;
}
function installedOnlyPackage(name, version) {
  return unindexedPackage(name, version);
}
function unindexedPackage(name, version) {
  return {
    name,
    version,
    description: "",
    upstreamAuthor: "",
    categories: [],
    url: "",
    license: "",
    devices: [],
    depends: [],
    conflicts: [],
    provides: [],
    osMin: null,
    osMax: null,
    osConstraints: null,
    compatible: true,
    status: "",
    donateUrl: null,
    readmeUrl: null,
    changelogUrl: null,
    released: "",
    firstReleased: "",
    downloads30d: 0,
    downloadsAll: 0,
    isFramework: false,
    hidden: false
  };
}
export {
  SEARCH_SORT_GROUPS,
  SORT_GROUPS,
  SORT_LABELS,
  comparatorFor,
  installedOnlyPackage,
  relevance,
  statsForSort
};
