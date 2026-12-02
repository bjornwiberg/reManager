// frontend/src/lib/updates.ts
function installedVersionOf(name, installedPackages, upgradeCandidates) {
  var _a, _b;
  return (_b = installedPackages.get(name)) != null ? _b : (_a = upgradeCandidates == null ? void 0 : upgradeCandidates.get(name)) == null ? void 0 : _a.from;
}
function availableUpdateNames(packages, installedPackages) {
  const names = [];
  for (const [name, installedVersion] of installedPackages) {
    const pkg = packages.find((p) => p.name === name);
    if (pkg && pkg.version !== installedVersion && pkg.compatible) names.push(name);
  }
  return names;
}
function withoutUninstalled(upgradeCandidates, installedBefore, installedAfter) {
  if (!upgradeCandidates) return upgradeCandidates;
  const uninstalled = [...installedBefore.keys()].filter((name) => !installedAfter.has(name) && upgradeCandidates.has(name));
  if (uninstalled.length === 0) return upgradeCandidates;
  const remaining = new Map(upgradeCandidates);
  for (const name of uninstalled) remaining.delete(name);
  return remaining;
}
function upgradeCandidateMap(candidates) {
  return new Map(Object.entries(candidates || {}).filter((e) => e[1] !== void 0));
}
export {
  availableUpdateNames,
  installedVersionOf,
  upgradeCandidateMap,
  withoutUninstalled
};
