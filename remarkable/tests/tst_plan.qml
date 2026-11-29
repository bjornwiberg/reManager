import QtQuick
import QtTest
import "../qml/js/plan.mjs" as Plan

// The staged-changes rules of the desktop app (frontend/src/tabs/ModsTab.tsx), ported to qml/js/plan.mjs.
TestCase {
    name: "Plan"

    function stagedInstall(names) {
        return Plan.stageInstalls(Plan.emptyPlan(), names, {}).plan
    }

    function test_stageInstalls() {
        var r = Plan.stageInstalls(Plan.emptyPlan(), ["a", "b"], {})
        compare(r.error, "")
        compare(r.plan.install, ["a", "b"])
        r = Plan.stageInstalls(r.plan, ["b", "c"], {})
        compare(r.plan.install, ["a", "b", "c"], "a mod already staged is not added twice")
    }

    function test_installBlockedWhileQueuedForRemoval() {
        var plan = Plan.stageRemoval(Plan.emptyPlan(), "a").plan
        var r = Plan.stageInstalls(plan, ["a", "b"], {})
        compare(r.error, "Cannot add a while it's queued for removal")
        compare(r.plan.install, ["b"])
    }

    function test_installRefusedDuringAnOsMismatch() {
        var r = Plan.stageInstalls(Plan.emptyPlan(), ["a"], { osMismatch: true, currentOs: "3.29.1" })
        compare(r.error, "Mods can be installed once they're updated for OS 3.29.1")
        compare(r.plan.install, [])
    }

    function test_toggleInstall() {
        var plan = Plan.toggleInstall(Plan.emptyPlan(), "a", {}).plan
        compare(plan.install, ["a"])
        plan = Plan.toggleInstall(plan, "a", {}).plan
        compare(plan.install, [])
    }

    function test_removalBlockedWhileQueuedForInstall() {
        var r = Plan.stageRemoval(stagedInstall(["a"]), "a")
        compare(r.error, "Cannot remove a while it's queued for installation")
        compare(r.plan.remove, [])
    }

    function test_toggleRemovalDropsAStagedUpgrade() {
        var plan = Plan.toggleUpgrade(Plan.emptyPlan(), "a").plan
        compare(plan.upgrade, ["a"])
        plan = Plan.toggleRemoval(plan, "a").plan
        compare(plan.remove, ["a"])
        compare(plan.upgrade, [])
        plan = Plan.toggleRemoval(plan, "a").plan
        compare(plan.remove, [], "toggling again takes it out")
    }

    function test_upgradeBlockedWhileQueuedForRemoval() {
        var plan = Plan.stageRemoval(Plan.emptyPlan(), "a").plan
        var r = Plan.toggleUpgrade(plan, "a")
        compare(r.error, "Cannot upgrade a while it's queued for removal")
        compare(r.plan.upgrade, [])
    }

    function test_upgradeAllSkipsRemovals() {
        var plan = Plan.stageRemoval(Plan.emptyPlan(), "b").plan
        plan = Plan.upgradeAll(plan, { a: { from: "1", to: "2" }, b: { from: "1", to: "2" } }, {}, [])
        compare(plan.upgrade, ["a"])
    }

    // Without candidates from Vellum, the desktop compares installed versions with the catalog.
    function test_upgradeAllFallsBackToTheCatalog() {
        var plan = Plan.upgradeAll(Plan.emptyPlan(), null, { a: "1.0", b: "2.0", c: "1.0" },
                                   [{ name: "a", version: "1.1", compatible: true }, { name: "b", version: "2.0", compatible: true },
                                    { name: "c", version: "1.1", compatible: false }])
        compare(plan.upgrade, ["a"])
    }

    function test_unqueueTakesAppliedNamesOutOfEveryList() {
        var plan = stagedInstall(["a", "x"])
        plan = Plan.toggleUpgrade(plan, "b").plan
        plan = Plan.stageRemoval(plan, "c").plan
        plan = Plan.unqueue(plan, ["a", "b", "c"])
        compare(plan.install, ["x"])
        compare(plan.upgrade, [])
        compare(plan.remove, [])
    }

    function test_installRequestPutsAnswersFirst() {
        var plan = stagedInstall(["app"])
        plan.answers = { providers: { launcher: "appload" }, companions: ["tripletap"], settledGates: ["xovi-extensions"] }
        compare(Plan.installRequest(plan), ["appload", "tripletap", "app"])
    }

    // "1 removal · 2 upgrades · 4 installs", counting what the solver added, as the desktop Changes bar does.
    function test_summary() {
        var plan = stagedInstall(["a", "b"])
        plan = Plan.stageRemoval(plan, "c").plan
        plan = Plan.toggleUpgrade(plan, "d").plan
        var resolution = { implied: ["dep1", "dep2"], impliedUpgrades: { e: { from: "1", to: "2" } }, impliedRemovals: [], questions: [], conflict: null }
        compare(Plan.summary(plan, resolution), "1 removal · 2 upgrades · 4 installs")
        compare(Plan.summary(Plan.stageRemoval(Plan.emptyPlan(), "c").plan, null), "1 removal")
        compare(Plan.count(plan), 4)
    }

    function test_detailPrefersConflictsThenQuestions() {
        var plan = stagedInstall(["a"])
        compare(Plan.detail(plan, { conflict: { entries: [], detail: "x" }, questions: [{}], implied: [] }), "Remove one of the conflicting mods to apply.")
        compare(Plan.detail(plan, { conflict: null, questions: [{}], implied: [] }), "A question to answer")
        compare(Plan.detail(plan, { conflict: null, questions: [{}, {}], implied: [] }), "2 questions to answer")
        compare(Plan.detail(plan, { conflict: null, questions: [], implied: [] }), "1 install")
    }

    function test_answerProviderAndGate() {
        var plan = stagedInstall(["app"])
        plan = Plan.answerQuestion(plan, { kind: "provider", virtual: "launcher", provider: "appload" })
        compare(plan.answers.providers, { launcher: "appload" })
        plan = Plan.answerQuestion(plan, { kind: "gate", gate: "xovi-extensions", companion: true })
        compare(plan.answers.settledGates, ["xovi-extensions"])
        compare(plan.answers.companions, ["tripletap"])
        plan = Plan.answerQuestion(plan, { kind: "gate", gate: "xovi-extensions", companion: false })
        compare(plan.answers.settledGates, ["xovi-extensions"])
        compare(plan.answers.companions, [], "answering no drops the companion")
    }

    function test_clearAll() {
        var plan = stagedInstall(["a"])
        plan.answers.providers = { v: "p" }
        plan = Plan.clearAll(plan)
        verify(Plan.isEmpty(plan))
        compare(plan.answers.providers, {})
    }

    // A backend stand-in: answers by method from a table, as a Promise.
    function fakeCall(table, log) {
        return function(method, args) {
            log.push({ method: method, args: args })
            var v = table[method]
            return Promise.resolve(typeof v === "function" ? v(args) : v)
        }
    }

    function settle(promise) {
        var out = { done: false }
        promise.then(function(v) { out.value = v; out.done = true }, function(e) { out.error = e; out.done = true })
        tryVerify(function() { return out.done }, 2000)
        return out
    }

    function test_resolveInstallsFindsImpliedPackagesAndUpgrades() {
        var log = []
        var call = fakeCall({
            "PackagesService.GetInstallChoices": [],
            "PackagesService.SimulateInstall": { packages: ["app", "dep", "xovi"], requested: ["app"], upgrades: { lib: { from: "1", to: "2" }, app: { from: "0", to: "1" } } }
        }, log)
        var r = settle(Plan.resolveInstalls(stagedInstall(["app"]), { call: call, device: "rmpp", installed: { xovi: "1" } })).value
        compare(r.pruned, false)
        compare(r.implied, ["dep"], "staged and installed mods are not implied")
        compare(Object.keys(r.impliedUpgrades), ["lib"], "a staged mod is not an implied upgrade")
        compare(r.questions, [])
        compare(r.conflict, null)
        compare(log[1].method, "PackagesService.SimulateInstall")
        compare(log[1].args, [["app"], [], "rmpp"])
    }

    function test_resolveInstallsAsksForProvidersAndGates() {
        var call = fakeCall({
            "PackagesService.GetInstallChoices": [{ virtual: "launcher", requiredBy: ["app"], providers: [] }],
            "PackagesService.SimulateInstall": function(args) { return { packages: ["other", "xovi-extensions"] } }
        }, [])
        var r = settle(Plan.resolveInstalls(stagedInstall(["app", "other"]), { call: call, device: "rmpp", installed: {} })).value
        compare(r.waiting, ["app"], "a mod waiting on a provider is held back from the simulation")
        compare(r.questions.length, 2)
        compare(r.questions[0].kind, "provider")
        compare(r.questions[1], { kind: "gate", gate: "xovi-extensions" })
    }

    function test_resolveInstallsReportsConflicts() {
        var call = fakeCall({
            "PackagesService.GetInstallChoices": [],
            "PackagesService.SimulateInstall": { error: "unable to select packages", conflicts: [{ queueEntry: "a", package: "a", blocks: "b" }] }
        }, [])
        var r = settle(Plan.resolveInstalls(stagedInstall(["a", "b"]), { call: call, device: "rmpp", installed: {} })).value
        compare(r.conflict.detail, "unable to select packages")
        compare(r.conflict.entries.length, 1)
    }

    // An answer that no longer applies (its gate left the tree) is pruned, and the caller resolves again with the pruned answers.
    function test_resolveInstallsPrunesStaleAnswers() {
        var plan = stagedInstall(["app"])
        plan.answers = { providers: {}, companions: ["tripletap"], settledGates: ["xovi-extensions"] }
        var call = fakeCall({
            "PackagesService.GetInstallChoices": [],
            "PackagesService.SimulateInstall": { packages: ["app"] }
        }, [])
        var r = settle(Plan.resolveInstalls(plan, { call: call, device: "rmpp", installed: {} })).value
        compare(r.pruned, true)
        compare(r.answers.settledGates, [])
        compare(r.answers.companions, [])
    }

    function test_resolveRemovals() {
        var log = []
        var plan = Plan.stageRemoval(Plan.emptyPlan(), "a").plan
        var call = fakeCall({ "PackagesService.SimulateUninstall": { packages: ["a", "a-extra"], installFirst: true } }, log)
        var r = settle(Plan.resolveRemovals(plan, { call: call, device: "rmpp" }, ["b"])).value
        compare(r.implied, ["a-extra"])
        compare(r.installFirst, true)
        compare(log[0].args, [["a"], ["b"], "rmpp"])
    }

    function test_resolveRemovalsFallsBackOnError() {
        var plan = Plan.stageRemoval(Plan.emptyPlan(), "a").plan
        var call = function() { return Promise.reject({ message: "boom" }) }
        var r = settle(Plan.resolveRemovals(plan, { call: call, device: "rmpp" }, [])).value
        compare(r.implied, [])
        compare(r.installFirst, false)
    }

    // What Backend.ApplyPlan receives: the phases' inputs, in the desktop's order.
    function test_applyRequest() {
        var plan = stagedInstall(["app"])
        plan = Plan.stageRemoval(plan, "old").plan
        plan = Plan.toggleUpgrade(plan, "lib").plan
        var install = { implied: ["dep"], impliedUpgrades: {}, waiting: [], questions: [], conflict: null }
        var removal = { implied: ["old-extra"], installFirst: false }
        var req = Plan.applyRequest(plan, install, removal, { device: "rmpp", osMismatch: false })
        compare(req, { device: "rmpp", remove: ["old"], upgrade: ["lib"], install: ["app"], installFirst: false,
                       planned: { remove: ["old", "old-extra"], upgrade: ["lib"], install: ["app", "dep"] } })
    }

    function test_applyRequestDuringOsMismatchInstallsNothing() {
        var plan = stagedInstall(["app"])
        var req = Plan.applyRequest(plan, null, null, { device: "rmpp", osMismatch: true })
        compare(req.install, [])
    }
}
