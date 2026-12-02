function __flatMap(list, f) { return Array.prototype.concat.apply([], Array.prototype.map.call(list, f)); }
// frontend/src/lib/followFeed.ts
function followFeedPackages(packages, follows, installedPackages, browseOnly) {
  if (follows.length === 0) return [];
  const baselines = new Map(follows.map((f) => [f.name, f.followedAt]));
  const acknowledged = new Set(__flatMap(follows, (f) => f.seen));
  return packages.filter((p) => {
    const followedAt = baselines.get(p.upstreamAuthor);
    if (!followedAt) return false;
    if (installedPackages.has(p.name)) return false;
    if (!browseOnly && !p.compatible) return false;
    if (!p.firstReleased || p.firstReleased <= followedAt) return false;
    return !acknowledged.has(p.name);
  }).sort((a, b) => (b.firstReleased || "").localeCompare(a.firstReleased || ""));
}

// frontend/src/lib/updates.ts
function availableUpdateNames(packages, installedPackages) {
  const names = [];
  for (const [name, installedVersion] of installedPackages) {
    const pkg = packages.find((p) => p.name === name);
    if (pkg && pkg.version !== installedVersion && pkg.compatible) names.push(name);
  }
  return names;
}

// frontend/src/lib/modsStatus.ts
var noPlanSolveFacts = { implied: 0, impliedRemovals: 0, conflict: false, openQuestions: 0 };
function deriveModsStatus(facts) {
  const { packages, installedPackages, upgradeCandidates, follows, installQueue, upgradeQueue, uninstallQueue, solve } = facts;
  const unread = followFeedPackages(packages.filter((p) => !p.hidden), follows, installedPackages, false).length;
  const upgradable = upgradeCandidates ? [...upgradeCandidates.keys()] : availableUpdateNames(packages, installedPackages);
  const unstaged = upgradable.filter((name) => !upgradeQueue.has(name)).length;
  const staged = installQueue.size + upgradeQueue.size + uninstallQueue.size;
  const planCount = staged + solve.implied + solve.impliedRemovals;
  const planLevel = staged === 0 ? null : solve.conflict ? "destructive" : solve.openQuestions > 0 ? "warning" : "pending";
  const dotWithoutPlan = unstaged > 0 ? "info" : unread > 0 ? "unread" : null;
  return {
    discover: { count: unread },
    installed: { count: installedPackages.size },
    upgrades: { count: upgradable.length, unstaged },
    plan: { count: planCount, level: planLevel },
    dot: planLevel != null ? planLevel : dotWithoutPlan,
    dotWithoutPlan
  };
}
export {
  deriveModsStatus,
  noPlanSolveFacts
};
