import QtQuick
import "js/plan.mjs" as Plan
import "lib/updates.mjs" as Updates
import "lib/format.mjs" as Format
import "lib/version.mjs" as Version

// What the views show and do, kept in one place: loaded from the backend, updated from its events, and the staged plan.
QtObject {
    id: app

    property var backend

    // The tablet.
    property string device: ""
    property var deviceInfo: ({})
    property string arch: ""
    property var xochitl: ({})
    property var updateService: ({})
    property var timezone: ({})
    property var systemTasks: []
    property var maintenance: ({})
    // The OS update review (System): the versions reMarkable offers, the newest, and whether the installed mods have builds for it.
    property var osVersions: []
    property string latestOS: ""
    property bool osCheckFailed: false
    property var osCompat: null
    property var hashtab: null
    readonly property bool osUpdateAvailable: latestOS !== "" && firmware !== "" && Version.compareVersions(latestOS, firmware) > 0

    // Mods.
    property var packages: []
    property var installed: ({})
    property var upgrades: ({})
    property var favorites: []
    // Developers followed ([{name, followedAt, seen}]): their mods first released since appear in "From developers you follow".
    property var follows: []
    property bool catalogLoading: false
    property bool catalogFailed: false
    // When the catalog was last loaded (Date.now()), for refreshing it after the tablet has slept (wakeCheck).
    property real catalogLoadedAt: 0

    // The staged changes and what Vellum says about them.
    property var plan: Plan.emptyPlan()
    property var installResolution: null
    property var removalResolution: null
    property bool solving: false
    property string planError: ""

    // Applying them (Backend.ApplyPlan), and the last result.
    property string planId: ""
    property bool applying: false
    property var applyRequest: null
    property string applyPhase: ""
    property var progress: ({ running: [], done: [], failed: [] })
    property var output: []
    property var applyResult: null
    property bool stopRequested: false

    // A question an operation asks (op:prompt), and a single operation from the System view.
    property var prompt: null
    property var operation: null
    property var lastOperation: null

    signal flash(string message)

    readonly property string deviceName: ({
        "rm1": "reMarkable 1", "rm2": "reMarkable 2", "rmpp": "Paper Pro", "rmppmove": "Paper Pro Move", "rmppure": "Paper Pure"
    })[device] || (deviceInfo.machine || "")
    readonly property string firmware: deviceInfo.firmware || ""
    readonly property var resolution: ({
        implied: installResolution ? installResolution.implied : [],
        impliedUpgrades: installResolution ? installResolution.impliedUpgrades : {},
        questions: installResolution ? installResolution.questions : [],
        conflict: installResolution ? installResolution.conflict : null,
        waiting: installResolution ? installResolution.waiting : [],
        impliedRemovals: removalResolution ? removalResolution.implied : []
    })
    readonly property int planCount: Plan.count(plan)
    // veManager does not remove itself: that is done over SSH (vellum del vemanager). Its own removal is not offered, and
    // changes that would take it out with something it needs (appload, xovi…) cannot be applied.
    readonly property string selfName: "vemanager"
    readonly property bool removesSelf: plan.remove.indexOf(selfName) >= 0 || resolution.impliedRemovals.indexOf(selfName) >= 0
    readonly property string planDetail: removesSelf ? "These changes would remove veManager itself; remove it over SSH instead"
        : checkingInterface ? "Checking the interface after the last changes; apply these once that has finished"
        : safetyBusy ? "A snapshot is being taken or restored; apply once it has finished"
        : Plan.detail(plan, resolution)
    readonly property bool canApply: planCount > 0 && !applying && !solving && !resolution.conflict && resolution.questions.length === 0 && !removesSelf
        && !checkingInterface && !safetyBusy
    readonly property int upgradeCount: Object.keys(upgrades || {}).length
    readonly property int installedCount: Object.keys(installed || {}).length
    readonly property bool autoUpdatesOn: !!(updateService && updateService.enabled)

    // Safety (docs/port/M7-snapshots.md): the snapshots, automatic rollback, and a snapshot taken or restored by hand.
    property string appVersion: ""      // veManager's version (SystemService.GetAppVersion), shown in System
    property var snapshots: []
    property bool autoRollback: true
    property var safetyStatus: null     // the snapshots' storage: usedMB, limitMB (automatic), neededMB, mods, freeMB
    property var snapshotJob: null      // {id, kind, step, done, ok, error, notes}
    property string applyStep: ""       // the snapshot step while a plan saves the current mods first
    readonly property bool safetyBusy: !!snapshotJob && !snapshotJob.done
    readonly property bool checkingInterface: !!applyResult && !!applyResult.safety
        && (applyResult.safety.health === "checking" || applyResult.safety.health === "rolling-back")

    function loadSafety() {
        call("Backend.Snapshots", [], function(list) { snapshots = list || [] })
        call("Backend.SafetySettings", [], function(s) { safetyStatus = s; autoRollback = !s || s.autoRollback !== false })
    }
    function setAutoRollback(on) {
        call("Backend.SetAutoRollback", [on], function() { autoRollback = on })
    }
    function takeSnapshot() {
        call("Backend.CreateSnapshot", [], function(id) { snapshotJob = { id: id, kind: "create", step: "Saving your current mods", done: false } },
            function(err) { snapshotJob = { id: "", kind: "create", done: true, ok: false, error: String(err) } })
    }
    function restoreSnapshot(id) {
        call("Backend.RestoreSnapshot", [id], function(job) { snapshotJob = { id: job, kind: "restore", step: "Starting", done: false } },
            function(err) { snapshotJob = { id: "", kind: "restore", done: true, ok: false, error: String(err) } })
    }
    // What System says about the snapshots' storage, sized automatically by the backend.
    function storageText() {
        var s = safetyStatus
        if (!s || !s.limitMB) return ""
        var size = function(mb) { return mb >= 1024 ? (Math.round(mb / 102.4) / 10) + " GB" : mb + " MB" }
        return "Using " + size(s.usedMB) + " of up to " + size(s.limitMB) + ", sized automatically for your " + s.mods + (s.mods === 1 ? " mod" : " mods") + " (" + size(s.neededMB) + " installed)"
    }
    function storageNote() {
        var s = safetyStatus
        if (!s || !s.limitMB || s.neededMB <= s.limitMB) return ""
        return "<b>Not enough free space to save every mod.</b> Those not saved come from Vellum on a restore, possibly as a newer version. Free up space on the tablet to save them all."
    }
    // The snapshot System asks to restore or delete; Main shows the dialogs over everything.
    property var restoreTarget: null
    property var restoreDiff: null
    property var deleteTarget: null
    function askRestore(snap) {
        restoreTarget = snap
        restoreDiff = null
        snapshotDiff(snap.id, function(d) { restoreDiff = d || { install: [], remove: [], failed: true } })
    }
    function restoreDiffText() {
        var d = restoreDiff
        if (!d) return "Working out what would change…"
        if (d.failed) return "Could not work out what would change."
        var lines = []
        ;(d.install || []).forEach(function(c) { lines.push(c.from ? "• " + c.name + " " + c.from + " → " + c.to : "• install " + c.name + " " + c.to) })
        ;(d.remove || []).forEach(function(n) { lines.push("• remove " + n) })
        if (!lines.length) return "The installed mods already match this snapshot."
        return lines.join("\n") + "\n\nThe interface restarts once at the end, so veManager closes and you may need to unlock the tablet. Open veManager again to see the result."
    }
    function snapshotTime(snap) { return snap ? Qt.formatDateTime(new Date(snap.created), "d MMM yyyy, hh:mm") : "" }
    function deleteSnapshot(id) {
        call("Backend.DeleteSnapshot", [id], function() { loadSafety() }, function(err) { showError(err.message || String(err)) })
    }
    function markKnownGood(id) { call("Backend.MarkKnownGood", [id], function() { loadSafety() }) }
    function snapshotDiff(id, onResult) { call("Backend.SnapshotDiff", [id], onResult, function() { onResult(null) }) }
    // The time, ticking while the interface is checked, so the banner can say how long is left (the backend watches for 3 minutes).
    property double now: Date.now()
    property Timer checkClock: Timer {
        interval: 15000; repeat: true; running: app.checkingInterface
        onTriggered: app.now = Date.now()
        onRunningChanged: app.now = Date.now()
    }
    function minutesLeftText() {
        var left = Math.ceil((new Date(applyResult.finishedAt).getTime() + 3 * 60000 - now) / 60000)
        return left <= 1 ? "Less than a minute left." : "About " + left + " minutes left."
    }
    function checkTimeLeft() {
        if (!checkingInterface || !applyResult.finishedAt) return ""
        if (applyResult.safety.health === "rolling-back") return "Putting your previous mods back."
        return minutesLeftText() + " Apply waits until then."
    }
    // Why the Safety controls are locked during the check: a restore or a changed setting could get in the way of a rollback.
    function safetyLockText() {
        if (!checkingInterface) return ""
        if (applyResult.safety.health === "rolling-back") return "Locked while veManager puts your previous mods back."
        return "Locked while veManager checks the interface after your changes, so nothing gets in the way of an automatic rollback."
            + (applyResult.finishedAt ? " " + minutesLeftText() : "")
    }
    // What the result banner says about the check after the last changes; "" when there is nothing to say.
    function safetyTitle(result) {
        var h = result && result.safety ? result.safety.health : ""
        return h === "checking" ? "Checking the interface after the changes"
            : h === "rolling-back" ? "Undoing the changes"
            : h === "rolled-back" ? "Changes undone"
            : h === "rollback-failed" ? "The interface runs without mods"
            : h === "interrupted" ? "The check after the changes was interrupted" : ""
    }

    function call(method, args, onResult, onError) {
        backend.call(method, args || [], onResult, onError || function(e) { console.warn(method + ": " + e.message) })
    }

    // ctx for plan.mjs: calls as Promises.
    function promiseCall(method, args) {
        return new Promise(function(resolve, reject) { backend.call(method, args, resolve, reject) })
    }

    function load() {
        loadConnection()
        call("Backend.Status", [], resumeFrom)
        call("Backend.LastPlan", [], function(r) { if (r && !applying) applyResult = r })
        // A restore restarts the interface, which closes veManager: its result is shown when it opens again.
        call("Backend.LastSnapshotJob", [], function(r) { if (r && r.job) snapshotJob = Object.assign({}, r, { done: true }) })
        call("Backend.LastOperation", [], function(r) { lastOperation = r })
        call("OperationsService.PendingOperationPrompt", [], function(p) { if (p) prompt = p })
        loadInstalled()
        call("PackagesService.GetFavorites", [], function(f) { favorites = f || [] })
        call("PackagesService.GetFollows", [], function(f) { follows = f || [] })
        loadSystem()
    }

    // Which tablet, then its details and the catalog. The backend connects to its own tablet when it starts, and a frontend that opens
    // at the same time can ask before that connect has finished and get no device; so this runs again once the backend says it is
    // connected (vellum:ready, metadata:loaded, connection:restored), as long as the device or its architecture is still unknown.
    function loadConnection() {
        call("ConnectionService.GetCurrentConnection", [], function(c) {
            if (c && c.deviceType)
                device = c.deviceType
            loadDevice()
        })
    }

    function loadDevice() {
        call("DeviceService.GetDeviceInfo", [], function(info) {
            deviceInfo = info || {}
            if (!device)
                return
            call("DeviceService.GetDeviceArchitecture", [device], function(a) { arch = a; loadCatalog() })
        })
    }

    function loadCatalog() {
        if (!device || !arch)
            return
        catalogLoading = true
        call("PackagesService.GetPackages", [device, firmware, arch], function(list) {
            packages = list || []
            catalogLoading = false
            catalogLoadedAt = Date.now()
        }, function(e) { catalogLoading = false; console.warn("GetPackages: " + e.message) })
        call("PackagesService.CatalogLoadFailed", [], function(failed) { catalogFailed = !!failed })
    }

    // quiet leaves out the message on failure, for a refresh nobody asked for.
    function refreshCatalog(quiet) {
        catalogLoading = true
        call("PackagesService.RefreshMetadata", [], function() { loadCatalog(); loadInstalled() }, function(e) {
            catalogLoading = false
            if (!quiet) flash("Could not refresh the catalog: " + e.message)
        })
    }

    // After the tablet has slept. Nothing tells the app it woke; but a timer that ticks every minute while awake sees the wall clock jump
    // over the time asleep. Then, if the catalog is older than staleAfter, it is refreshed, after wakeDelay so Wi-Fi is back first.
    property real wakeTickMs: 60 * 1000
    property real staleAfter: 60 * 60 * 1000
    property real wakeDelay: 30 * 1000
    property real lastTick: 0
    function wakeCheck(now) {
        var slept = lastTick > 0 && now - lastTick > 3 * wakeTickMs
        lastTick = now
        if (slept && catalogLoadedAt > 0 && now - catalogLoadedAt > staleAfter)
            wakeRefresh.restart()
    }
    property Timer wakeTimer: Timer {
        interval: app.wakeTickMs; repeat: true; running: true
        onTriggered: app.wakeCheck(Date.now())
    }
    property Timer wakeRefresh: Timer {
        interval: app.wakeDelay
        onTriggered: if (!app.applying && !app.catalogLoading) app.refreshCatalog(true)
    }

    function loadInstalled() {
        call("PackagesService.GetInstalledPackagesWithVersions", [], function(i) { installed = i || {}; resolveSoon() })
        call("PackagesService.GetUpgradeCandidates", [], function(u) { upgrades = u || {} })
    }

    function loadOSReview() {
        call("OSService.GetAvailableOSVersions", [], function(list) {
            osCheckFailed = false
            osVersions = list || []
            var latest = osVersions.filter(function(v) { return v.isLatest })[0]
            latestOS = latest ? latest.version : ""
            osCompat = null
            checkOSCompatibility()
        }, function() { osCheckFailed = true; osVersions = []; latestOS = "" })
    }
    // Once both the newest OS and the tablet's are known (they arrive separately), and again after installs change the mods.
    onOsUpdateAvailableChanged: checkOSCompatibility()
    function checkOSCompatibility() {
        if (!osUpdateAvailable) return
        call("PackagesService.CheckOSCompatibility", [latestOS], function(c) { osCompat = c }, function() {
            osCompat = { compatible: [], incompatible: [], noConstraint: [], fetchFailed: true }
        })
    }

    function loadSystem() {
        call("DeviceService.GetXochitlStatus", [], function(s) { xochitl = s || {} })
        call("DeviceService.GetUpdateServiceStatus", [], function(s) { updateService = s || {} })
        call("DeviceService.GetTimezoneStatus", [], function(s) { timezone = s || {} })
        call("PackagesService.GetSystemTasksInfo", [], function(t) { systemTasks = t || [] })
        call("PackagesService.GetAllMaintenanceCommands", [], function(m) { maintenance = m || {} })
        call("DeviceService.CheckHashtabVersion", [], function(h) { hashtab = h })
        loadOSReview()
        loadSafety()
        call("SystemService.GetAppVersion", [], function(v) { appVersion = v || "" })
    }

    // resumeFrom picks up a plan that was running when this frontend attached.
    function resumeFrom(status) {
        if (!status || !status.plan)
            return
        planId = status.plan.id
        applyRequest = status.plan.request
        applyPhase = status.plan.phase
        applying = true
        stopRequested = !!status.plan.stopping
        applyResult = null
        for (var i = 0; i < status.operations.length; i++) {
            var op = status.operations[i]
            if (op.prompt)
                prompt = op.prompt
        }
    }

    // Staging. Each change re-resolves the plan after a pause, as the desktop does.
    function setPlan(result) {
        if (result.error)
            showError(result.error)
        if (result.plan !== plan) {
            plan = result.plan
            resolveSoon()
        }
    }

    function showError(message) {
        planError = message
        flash(message)
    }

    function isStaged(list, name) { return plan[list].indexOf(name) >= 0 }
    function toggleInstall(name) { setPlan(Plan.toggleInstall(plan, name, {})) }
    function toggleRemoval(name) { setPlan(Plan.toggleRemoval(plan, name)) }
    function toggleUpgrade(name) { setPlan(Plan.toggleUpgrade(plan, name)) }
    function upgradeAll() { setPlan({ plan: Plan.upgradeAll(plan, upgrades, installed, packages), error: "" }) }
    function takeOut(name) {
        var next = Plan.unqueue(plan, [name])
        setPlan({ plan: next, error: "" })
    }
    function clearPlan() { setPlan({ plan: Plan.clearAll(), error: "" }) }
    function answer(answerObject) { setPlan({ plan: Plan.answerQuestion(plan, answerObject), error: "" }) }

    // Mods that cannot be added because they conflict with one installed or staged ({name: {conflictsWith, queued}}), as the desktop's
    // ModsTab asks for them: the installed mods without those staged for removal, and the install request.
    property var conflicts: ({})
    property Timer conflictsTimer: Timer {
        interval: 300
        onTriggered: app.loadConflicts()
    }
    onInstalledChanged: conflictsTimer.restart()
    onPlanChanged: conflictsTimer.restart()
    function loadConflicts() {
        if (!device || applying)
            return
        var remaining = {}
        for (var name in installed)
            if (plan.remove.indexOf(name) < 0) remaining[name] = installed[name]
        call("PackagesService.GetPackageConflicts", [remaining, Plan.installRequest(plan), device, firmware], function(c) { conflicts = c || {} })
    }
    // "Conflicts with X, which is installed", or "", as the desktop words it.
    function conflictText(name) {
        var c = conflicts[name]
        if (!c) return ""
        return "Conflicts with " + c.conflictsWith + ", which is " + (c.queued ? "queued" : "installed")
    }

    // The action a mod row offers for a mod in its current state.
    // In Discover an installed mod shows Installed, as on the desktop; removing it is the Installed tab's.
    function actionFor(name, context) {
        if (isStaged("install", name)) return "added"
        if (isStaged("remove", name)) return "removing"
        if (isStaged("upgrade", name)) return "upgrading"
        if (name === selfName && installed[name] !== undefined) return "self"
        if (installed[name] !== undefined) return context === "discover" ? "installed" : "remove"
        if (conflicts[name]) return "conflicts"
        var pkg = packageNamed(name)
        if (pkg && pkg.compatible === false) return "incompatible"
        return "add"
    }
    // Why a mod does not suit this tablet, as the desktop labels it ("Other models", "Needs OS 3.26 – 3.27"), or "".
    function incompatibleLabel(name) {
        var pkg = packageNamed(name)
        return pkg && pkg.compatible === false ? Format.incompatibleReasonLabel(pkg) : ""
    }
    function act(name) {
        var action = actionFor(name)
        if (action === "add" || action === "added") toggleInstall(name)
        else if (action === "remove" || action === "removing") toggleRemoval(name)
        else if (action === "upgrading") toggleUpgrade(name)
    }

    function isFavorite(name) { return favorites.indexOf(name) >= 0 }
    function toggleFavorite(name) {
        call("PackagesService.ToggleFavorite", [name], function(starred) {
            var next = favorites.filter(function(n) { return n !== name })
            if (starred) next.push(name)
            favorites = next
        })
    }

    function isFollowing(dev) { return follows.some(function(f) { return f.name === dev }) }
    function toggleFollow(dev) {
        call("PackagesService.ToggleFollow", [dev], function(now) {
            var rest = follows.filter(function(f) { return f.name !== dev })
            if (now) rest.push({ name: dev, followedAt: new Date().toISOString(), seen: [] })
            follows = rest
        })
    }
    // A mod from the follow feed that was acted on drops out of it, as on the desktop.
    function markSeen(name) {
        var pkg = packageNamed(name)
        if (!pkg || !isFollowing(pkg.upstreamAuthor)) return
        call("PackagesService.SetPackageSeen", [pkg.upstreamAuthor, name, true], function() {
            follows = follows.map(function(f) {
                return f.name === pkg.upstreamAuthor && (f.seen || []).indexOf(name) < 0 ? Object.assign({}, f, { seen: (f.seen || []).concat([name]) }) : f
            })
        })
    }

    function packageNamed(name) {
        for (var i = 0; i < packages.length; i++)
            if (packages[i].name === name) return packages[i]
        return null
    }

    property Timer resolveTimer: Timer {
        interval: 400
        onTriggered: app.resolve()
    }
    function resolveSoon() {
        if (!device)
            return
        solving = Plan.count(plan) > 0
        resolveTimer.restart()
    }

    property int resolveGeneration: 0
    function resolve() {
        var generation = ++resolveGeneration
        var snapshot = plan
        var ctx = { call: promiseCall, device: device, installed: installed }
        Plan.resolveInstalls(snapshot, ctx).then(function(r) {
            if (generation !== resolveGeneration)
                return null
            if (r.pruned) {
                var pruned = Plan.emptyPlan()
                pruned.install = snapshot.install; pruned.remove = snapshot.remove; pruned.upgrade = snapshot.upgrade; pruned.answers = r.answers
                plan = pruned
                resolve()
                return null
            }
            installResolution = r
            if (!r.conflict) planError = ""
            return Plan.resolveRemovals(snapshot, ctx, Plan.solvableInstalls(snapshot, r))
        }).then(function(removal) {
            if (generation !== resolveGeneration || removal === null)
                return
            removalResolution = removal
            solving = false
        }, function(e) {
            if (generation === resolveGeneration) solving = false
            console.warn("plan check failed: " + (e && e.message ? e.message : e))
        })
    }

    // Applying.
    function apply() {
        if (!canApply)
            return
        var request = Plan.applyRequest(plan, installResolution, removalResolution, { device: device, osMismatch: false })
        applyRequest = request
        applyResult = null
        progress = { running: [], done: [], failed: [] }
        output = []
        stopRequested = false
        call("Backend.ApplyPlan", [request], function(id) {
            planId = id
            applying = true
        }, function(e) { showError(e.message) })
    }

    function stop() {
        if (!applying) return
        stopRequested = true
        call("Backend.StopPlan", [planId])
    }

    // The plan whose banner was dismissed while its interface check still ran: the check's end shows it again only if the changes were
    // undone or that failed, which must be seen.
    property string dismissedPlan: ""
    function dismissResult() {
        if (checkingInterface && applyResult) {
            dismissedPlan = applyResult.planId
            applyResult = null
            return
        }
        applyResult = null
        call("Backend.ClearLastPlan", [])
    }
    function dismissSnapshotJob() {
        snapshotJob = null
        call("Backend.ClearLastSnapshotJob", [])
    }

    function respond(response) {
        if (!prompt) return
        call("OperationsService.RespondToOperation", [prompt.id, response])
        prompt = null
    }

    // A single operation (System view): restart the interface, rescan, sleep screen, time zone, automatic updates, mod commands.
    property int operationCounter: 0
    function runOperation(title, method, argsAfterId) {
        var id = "op-" + Date.now() + "-" + (++operationCounter)
        operation = { id: id, title: title, output: "", done: false, ok: false, error: "" }
        call(method, [id].concat(argsAfterId || []), null, function(e) {
            operation = { id: id, title: title, output: "", done: true, ok: false, error: e.message }
        })
    }

    function inPlan(id) { return planId !== "" && id.indexOf(planId + "-") === 0 }

    function handleEvent(name, data) {
        switch (name) {
        case "backend:hello":
            load()
            break
        case "metadata:loaded":
            if (!device || !arch) loadConnection()
            else loadCatalog()
            break
        case "vellum:ready":
            if (!device || !arch) loadConnection()
            loadInstalled()
            break
        case "connection:restored":
            if (!device || !arch) loadConnection()
            break
        case "op:progress":
            if (inPlan(data.id) && data.progress) {
                var p = data.progress, next = { running: [], done: progress.done.slice(), failed: progress.failed.slice() }
                if (p.message) appendOutput(p.message)
                if (p.component) {
                    if (p.status === "completed") { if (next.done.indexOf(p.component) < 0) next.done.push(p.component) }
                    else if (p.status === "error") { if (next.failed.indexOf(p.component) < 0) next.failed.push(p.component) }
                    else next.running = [p.component]
                }
                progress = next
            }
            break
        case "op:output":
            if (inPlan(data.id) && !data.hook) appendOutput(data.text)
            else if (operation && data.id === operation.id) operation = Object.assign({}, operation, { output: operation.output + data.text })
            break
        case "op:prompt":
            prompt = data
            break
        case "backend:auto-answered":
            if (prompt && prompt.id === data.id) prompt = null
            break
        case "op:stalled":
            // The backend cancels it; its op:done follows, and shows this instead of "canceled".
            if (operation && data.id === operation.id) operation = Object.assign({}, operation, { stalled: data.message })
            break
        case "op:done":
            if (prompt && prompt.id === data.id) prompt = null
            if (operation && data.id === operation.id) {
                operation = Object.assign({}, operation, { done: true, ok: data.ok, error: operation.stalled || data.error || "" })
                loadSystem()
            }
            break
        case "plan:phase":
            if (data.planId === planId || !planId) { planId = data.planId; applyPhase = data.phase; applying = true }
            break
        case "plan:done":
            finishPlan(data)
            break
        case "plan:safety":
            if (!applying) {
                var health = data.safety ? data.safety.health : ""
                var undone = health === "rolled-back" || health === "rollback-failed" || health === "rolling-back"
                if (data.planId !== dismissedPlan || undone) applyResult = data
            }
            if (!data.safety || data.safety.health !== "rolling-back") applyStep = ""
            loadSafety()
            if (data.safety && data.safety.health === "rolled-back") loadInstalled()
            break
        case "snapshot:progress":
            if (data.job === planId) applyStep = data.step
            else if (snapshotJob && data.job === snapshotJob.id) snapshotJob = Object.assign({}, snapshotJob, { step: data.step })
            break
        case "snapshot:done":
            if (snapshotJob && data.job === snapshotJob.id) snapshotJob = Object.assign({}, snapshotJob, data, { done: true })
            loadSafety()
            loadInstalled()
            break
        }
    }

    function appendOutput(text) {
        if (!text) return
        var lines = output.concat(String(text).replace(/\n$/, "").split("\n"))
        output = lines.length > 500 ? lines.slice(lines.length - 500) : lines
    }

    function finishPlan(done) {
        applying = false
        applyStep = ""
        applyResult = done
        applyPhase = ""
        var applied = []
        var req = done.request || {}
        if (done.done.indexOf("remove") >= 0) applied = applied.concat(req.remove || [])
        if (done.done.indexOf("upgrade") >= 0) applied = applied.concat(req.upgrade || [])
        if (done.done.indexOf("install") >= 0) applied = applied.concat(req.install || [])
        plan = Plan.unqueue(plan, applied)
        installResolution = null
        removalResolution = null
        loadInstalled()
        loadSystem()
    }

    property Connections events: Connections {
        target: app.backend
        function onEvent(name, data) { app.handleEvent(name, data) }
    }
}
