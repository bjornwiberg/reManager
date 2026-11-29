// The list of staged changes, ported from the desktop app's Mods tab (frontend/src/tabs/ModsTab.tsx, components/mods/InstallQuestionDialog.tsx).
// + / Remove / Upgrade only stage; the plan is resolved against Vellum (dependencies, questions, conflicts) and applied as one run by
// the backend (Backend.ApplyPlan), so it carries on when the frontend closes or xochitl restarts.
//
// A plan is a plain object, never changed in place: every function returns a new one.
//   { install: [names], remove: [names], upgrade: [names], answers: { providers: {virtual: provider}, companions: [], settledGates: [] } }
// Async functions take ctx.call(method, args) returning a Promise of the result, and ctx.device.

export const GATES = ["oxide", "xovi-extensions"]
export const GATE_COMPANION = { "oxide": "launcherctl-oxide", "xovi-extensions": "tripletap" }
export const COMPANION_GATE = { "launcherctl-oxide": "oxide", "tripletap": "xovi-extensions" }

function noAnswers() {
    return { providers: {}, companions: [], settledGates: [] }
}

export function emptyPlan() {
    return { install: [], remove: [], upgrade: [], answers: noAnswers() }
}

function copy(plan) {
    return {
        install: plan.install.slice(),
        remove: plan.remove.slice(),
        upgrade: plan.upgrade.slice(),
        answers: {
            providers: Object.assign({}, plan.answers.providers),
            companions: plan.answers.companions.slice(),
            settledGates: plan.answers.settledGates.slice(),
        },
    }
}

function has(list, name) {
    return list.indexOf(name) >= 0
}

function without(list, name) {
    return list.filter(function (n) { return n !== name })
}

// opts: { osMismatch, currentOs }. Returns { plan, error }, error "" when nothing was refused.
export function stageInstalls(plan, names, opts) {
    opts = opts || {}
    if (opts.osMismatch)
        return { plan: plan, error: "Mods can be installed once they're updated for OS " + opts.currentOs }
    var error = ""
    var blocked = names.filter(function (n) { return has(plan.remove, n) })
    if (blocked.length)
        error = "Cannot add " + blocked[0] + " while it's queued for removal"
    var added = names.filter(function (n) { return !has(plan.remove, n) && !has(plan.install, n) })
    if (!added.length)
        return { plan: plan, error: error }
    var next = copy(plan)
    added.forEach(function (n) { if (!has(next.install, n)) next.install.push(n) })
    return { plan: next, error: error }
}

export function unstageInstall(plan, name) {
    var next = copy(plan)
    next.install = without(next.install, name)
    if (!next.install.length)
        next.answers = noAnswers()
    return next
}

export function toggleInstall(plan, name, opts) {
    if (has(plan.install, name))
        return { plan: unstageInstall(plan, name), error: "" }
    return stageInstalls(plan, [name], opts)
}

export function stageRemoval(plan, name) {
    if (has(plan.install, name))
        return { plan: plan, error: "Cannot remove " + name + " while it's queued for installation" }
    if (has(plan.remove, name))
        return { plan: plan, error: "" }
    var next = copy(plan)
    next.remove.push(name)
    return { plan: next, error: "" }
}

export function toggleRemoval(plan, name) {
    if (has(plan.remove, name)) {
        var next = copy(plan)
        next.remove = without(next.remove, name)
        return { plan: next, error: "" }
    }
    var dropped = copy(plan)
    dropped.upgrade = without(dropped.upgrade, name)
    var r = stageRemoval(dropped, name)
    return r.error ? { plan: plan, error: r.error } : r
}

export function toggleUpgrade(plan, name) {
    if (!has(plan.upgrade, name) && has(plan.remove, name))
        return { plan: plan, error: "Cannot upgrade " + name + " while it's queued for removal" }
    var next = copy(plan)
    next.upgrade = has(next.upgrade, name) ? without(next.upgrade, name) : next.upgrade.concat([name])
    return { plan: next, error: "" }
}

// candidates: {name: {from, to}} from GetUpgradeCandidates, or null when Vellum gave none; then installed ({name: version}) is compared
// with the catalog (packages), as the desktop does.
export function upgradeAll(plan, candidates, installed, packages) {
    var toUpdate = []
    if (candidates) {
        toUpdate = Object.keys(candidates)
    } else {
        Object.keys(installed || {}).forEach(function (name) {
            var pkg = (packages || []).find(function (p) { return p.name === name })
            if (pkg && pkg.version !== installed[name] && pkg.compatible)
                toUpdate.push(name)
        })
    }
    var eligible = toUpdate.filter(function (n) { return !has(plan.remove, n) })
    if (!eligible.length)
        return plan
    var next = copy(plan)
    eligible.forEach(function (n) { if (!has(next.upgrade, n)) next.upgrade.push(n) })
    return next
}

// unqueue takes names that were applied out of every list.
export function unqueue(plan, names) {
    if (!names.length)
        return plan
    var next = copy(plan)
    var applied = function (n) { return !has(names, n) }
    next.install = next.install.filter(applied)
    next.remove = next.remove.filter(applied)
    next.upgrade = next.upgrade.filter(applied)
    if (!next.install.length)
        next.answers = noAnswers()
    return next
}

export function clearAll() {
    return emptyPlan()
}

export function isEmpty(plan) {
    return !plan.install.length && !plan.remove.length && !plan.upgrade.length
}

export function count(plan) {
    return plan.install.length + plan.remove.length + plan.upgrade.length
}

// installRequest is what goes to Vellum: chosen providers and companions first, then the staged mods, once each.
export function installRequest(plan) {
    var out = []
    var add = function (n) { if (!has(out, n)) out.push(n) }
    Object.keys(plan.answers.providers).forEach(function (v) { add(plan.answers.providers[v]) })
    plan.answers.companions.forEach(add)
    plan.install.forEach(add)
    return out
}

export function answerQuestion(plan, answer) {
    var next = copy(plan)
    if (answer.kind === "provider") {
        next.answers.providers[answer.virtual] = answer.provider
        return next
    }
    var companion = GATE_COMPANION[answer.gate]
    if (!has(next.answers.settledGates, answer.gate))
        next.answers.settledGates.push(answer.gate)
    next.answers.companions = without(next.answers.companions, companion)
    if (answer.companion)
        next.answers.companions.push(companion)
    return next
}

export function dropCompanion(plan, name) {
    var next = copy(plan)
    next.answers.companions = without(next.answers.companions, name)
    return next
}

function counted(n, one, many) {
    return n + " " + (n === 1 ? one : many)
}

function impliedUpgradeNames(plan, resolution) {
    var upgrades = (resolution && resolution.impliedUpgrades) || {}
    return Object.keys(upgrades).filter(function (n) { return !has(plan.upgrade, n) })
}

// summary is the Changes bar's line: "1 removal · 2 upgrades · 4 installs", counting what the solver added. resolution merges the install
// resolution (implied, impliedUpgrades) and the removal one (impliedRemovals); null counts only what is staged.
export function summary(plan, resolution) {
    var r = resolution || {}
    var removals = plan.remove.length + (r.impliedRemovals || []).length
    var upgrades = plan.upgrade.length + impliedUpgradeNames(plan, r).length
    var installs = plan.install.length + (r.implied || []).length
    var parts = []
    if (removals) parts.push(counted(removals, "removal", "removals"))
    if (upgrades) parts.push(counted(upgrades, "upgrade", "upgrades"))
    if (installs) parts.push(counted(installs, "install", "installs"))
    return parts.join(" · ")
}

export function detail(plan, resolution) {
    var r = resolution || {}
    if (r.conflict)
        return "Remove one of the conflicting mods to apply."
    var questions = (r.questions || []).length
    if (questions)
        return questions === 1 ? "A question to answer" : questions + " questions to answer"
    return summary(plan, r)
}

// keptProviders keeps only the chosen providers some request still needs, asking again as each one kept can pull in another choice.
function keptProviders(ctx, queue, providers) {
    var kept = {}
    if (!Object.keys(providers).length)
        return Promise.resolve(kept)
    var round = function () {
        var request = Object.keys(kept).map(function (v) { return kept[v] }).concat(queue)
        return ctx.call("PackagesService.GetInstallChoices", [request, ctx.device]).then(function (choices) {
            var newlyNeeded = (choices || []).map(function (c) { return c.virtual })
                .filter(function (v) { return providers[v] && !kept[v] })
            if (!newlyNeeded.length)
                return kept
            newlyNeeded.forEach(function (v) { kept[v] = providers[v] })
            return round()
        })
    }
    return round()
}

function simulate(ctx, installs, removals) {
    if (!installs.length)
        return Promise.resolve(null)
    return ctx.call("PackagesService.SimulateInstall", [installs, removals, ctx.device])
}

// resolveInstalls solves the staged installs against Vellum. ctx: { call, device, installed: {name: version} }. Resolves to
//   { pruned, answers, waiting, questions, conflict, implied, impliedUpgrades }
// pruned means some answers no longer applied: store answers in the plan and resolve again, as the desktop's effect re-runs.
export function resolveInstalls(plan, ctx) {
    var answers = plan.answers
    var installed = ctx.installed || {}
    var empty = { pruned: false, answers: answers, waiting: [], questions: [], conflict: null, implied: [], impliedUpgrades: {} }
    if (!plan.install.length)
        return Promise.resolve(Object.assign(empty, { answers: noAnswers() }))
    var queue = plan.install.slice()
    var providers, request, choices, held, solvable, sim, tree
    return keptProviders(ctx, queue, answers.providers).then(function (kept) {
        providers = kept
        request = installRequest({ install: queue, answers: { providers: providers, companions: answers.companions, settledGates: answers.settledGates } })
        return ctx.call("PackagesService.GetInstallChoices", [request, ctx.device])
    }).then(function (result) {
        choices = result || []
        held = []
        choices.forEach(function (c) { (c.requiredBy || []).forEach(function (n) { if (!has(held, n)) held.push(n) }) })
        solvable = request.filter(function (n) { return !has(held, n) })
        return simulate(ctx, solvable, plan.remove)
    }).then(function (result) {
        sim = result
        tree = sim && !sim.error ? (sim.packages || []) : []
        if (answers.settledGates.length && answers.companions.length) {
            var bare = solvable.filter(function (n) { return !has(answers.companions, n) })
            return simulate(ctx, bare, plan.remove).then(function (bareSim) {
                return bareSim && !bareSim.error ? (bareSim.packages || []) : null
            })
        }
        return sim && !sim.error ? tree : null
    }).then(function (gateTree) {
        var settledGates = gateTree
            ? answers.settledGates.filter(function (g) { return has(gateTree, g) })
            : answers.settledGates
        var companions = answers.companions.filter(function (n) { return has(settledGates, COMPANION_GATE[n]) })
        var pruned = Object.keys(providers).length !== Object.keys(answers.providers).length
            || settledGates.length !== answers.settledGates.length
            || companions.length !== answers.companions.length
        if (pruned)
            return Object.assign(empty, { pruned: true, answers: { providers: providers, companions: companions, settledGates: settledGates } })

        var openGates = GATES.filter(function (g) {
            return has(tree, g) && installed[g] === undefined && !has(answers.settledGates, g)
        })
        var questions = choices.map(function (choice) { return { kind: "provider", choice: choice } })
            .concat(openGates.map(function (g) { return { kind: "gate", gate: g } }))
        var answered = Object.keys(answers.providers).map(function (v) { return answers.providers[v] }).concat(answers.companions)
        var implied = (sim && !sim.error ? tree : answered)
            .filter(function (n) { return !has(queue, n) && installed[n] === undefined })
        var impliedUpgrades = {}
        var upgrades = sim && !sim.error ? (sim.upgrades || {}) : {}
        Object.keys(upgrades).forEach(function (n) { if (!has(queue, n)) impliedUpgrades[n] = upgrades[n] })
        return {
            pruned: false,
            answers: answers,
            waiting: held,
            questions: questions,
            conflict: sim && sim.error ? { entries: sim.conflicts || [], detail: sim.error } : null,
            implied: implied,
            impliedUpgrades: impliedUpgrades,
        }
    })
}

// solvableInstalls is the install request without the mods still waiting on an answer.
export function solvableInstalls(plan, installResolution) {
    var waiting = (installResolution && installResolution.waiting) || []
    return installRequest(plan).filter(function (n) { return !has(waiting, n) })
}

// resolveRemovals asks Vellum what the staged removals take with them, and whether installs must run first so a removal does not purge
// what they need. Falls back to the staged removals alone if the simulation fails, as the desktop does.
export function resolveRemovals(plan, ctx, installs) {
    if (!plan.remove.length)
        return Promise.resolve({ implied: [], installFirst: false })
    return ctx.call("PackagesService.SimulateUninstall", [plan.remove, installs || [], ctx.device]).then(function (sim) {
        var removed = sim && sim.packages && sim.packages.length ? sim.packages : plan.remove
        return { implied: removed.filter(function (n) { return !has(plan.remove, n) }), installFirst: !!(sim && sim.installFirst) }
    }, function () {
        return { implied: [], installFirst: false }
    })
}

// applyRequest is the argument to Backend.ApplyPlan. planned lists every mod each phase touches, the solver's additions included, for
// progress; the phases themselves get what the desktop passes to UninstallPackages, RunPackageUpgrade and InstallPackages.
export function applyRequest(plan, installResolution, removalResolution, opts) {
    var installs = opts.osMismatch || !plan.install.length ? [] : installRequest(plan)
    var install = installResolution || {}
    var removal = removalResolution || {}
    var implied = installs.length ? (install.implied || []) : []
    var impliedUpgrades = installs.length ? Object.keys(install.impliedUpgrades || {}).filter(function (n) { return !has(plan.upgrade, n) }) : []
    return {
        device: opts.device,
        remove: plan.remove.slice(),
        upgrade: plan.upgrade.slice(),
        install: installs,
        installFirst: plan.remove.length > 0 && !!removal.installFirst,
        planned: {
            remove: plan.remove.concat(plan.remove.length ? (removal.implied || []) : []),
            upgrade: plan.upgrade.slice(),
            install: installs.filter(function (n) { return has(plan.install, n) }).concat(implied).concat(impliedUpgrades),
        },
    }
}
