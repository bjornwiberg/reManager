//go:build integration

package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"reManager/internal/executor"
	"reManager/internal/vellum"
)

// veManager's snapshots against the real Vellum on the fake tablet (docs/port/M7-snapshots.md): a restore over SSH puts back an older
// version and removes what was added since, and a plan that makes the interface crash is rolled back by the daemon.

func otherPlainMod(t *testing.T, app *testApp, not string) string {
	t.Helper()
	for _, name := range modsCatalogPicks(app, func(pkg PackageInfo) bool { return len(pkg.Depends) == 0 && len(pkg.Provides) == 0 }) {
		if name != not {
			return name
		}
	}
	t.Fatal("no second plain mod in the catalog")
	return ""
}

func TestPortSnapshotRestoresOverSSH(t *testing.T) {
	requireDocker(t)
	tablet, app := vellumTablet(t)
	installPortBinaries(t, tablet)
	snapshotCmd := "HOME=/home/root /fake/entry snapshot "

	name, older := modsUpgradableMod(t, app)
	modsInstallOlder(t, tablet, app, name, older)
	worldBefore := tablet.run("cat " + vellum.VellumRoot + "/etc/apk/world")

	out := tablet.run(snapshotCmd + "create 2>&1")
	if !strings.Contains(out, "Took snapshot") {
		t.Fatalf("snapshot create:\n%s", out)
	}
	id := strings.Fields(out[strings.Index(out, "Took snapshot")+len("Took snapshot"):])[0]
	// Then: the mod upgraded, another one added.
	extra := otherPlainMod(t, app, name)
	modsVellum(t, tablet, "add -u "+name)
	modsVellum(t, tablet, "add "+extra)
	versions := modsInstalledVersions(t, app)
	if versions[name] == older || versions[extra] == "" {
		t.Fatalf("arranging the changes: %s at %q, %s at %q", name, versions[name], extra, versions[extra])
	}

	show := tablet.run(snapshotCmd + "show " + id + " 2>&1")
	if !strings.Contains(show, "change   "+name) || !strings.Contains(show, "remove   "+extra) {
		t.Fatalf("snapshot show:\n%s", show)
	}
	out = tablet.run(snapshotCmd + "restore " + id + " 2>&1")
	if !strings.Contains(out, "Restored") {
		t.Fatalf("snapshot restore:\n%s", out)
	}
	versions = modsInstalledVersions(t, app)
	if versions[name] != older {
		t.Errorf("%s is at %q after the restore, want %s\n%s", name, versions[name], older, out)
	}
	if v, ok := versions[extra]; ok {
		t.Errorf("%s (%s) is still installed after the restore", extra, v)
	}
	// No pins left behind: the world file is as it was.
	worldAfter := tablet.run("cat " + vellum.VellumRoot + "/etc/apk/world")
	if fields(worldAfter) != fields(worldBefore) {
		t.Errorf("world after the restore:\n%s\nwant:\n%s", worldAfter, worldBefore)
	}
	if again := tablet.run(snapshotCmd + "show " + id + " 2>&1"); !strings.Contains(again, "No changes") {
		t.Errorf("after the restore, show says:\n%s", again)
	}
	// The mods from just before the restore were saved, so the restore can be undone.
	if list := tablet.run(snapshotCmd + "list 2>&1"); !strings.Contains(list, "pre-restore") {
		t.Errorf("no snapshot from before the restore:\n%s", list)
	}
	if undo := tablet.run(snapshotCmd + "show last 2>&1"); !strings.Contains(undo, "remove   "+extra) && !strings.Contains(undo, "install  "+extra) {
		t.Errorf("the snapshot from before the restore should bring %s back:\n%s", extra, undo)
	}
}

// addSomePlainMod installs the first plain mod (no dependencies) that installs cleanly on the fake tablet: some run scripts its
// userland cannot.
func addSomePlainMod(t *testing.T, tablet *fakeTablet, app *testApp) string {
	t.Helper()
	for _, name := range modsCatalogPicks(app, func(pkg PackageInfo) bool { return len(pkg.Depends) == 0 && len(pkg.Provides) == 0 }) {
		// Judged by what is installed: with launcherctl's scripts unrunnable here, every apk run reports errors.
		tablet.tryRun(vellum.VellumBin + " add " + name + " 2>&1")
		if _, installed := modsInstalledVersions(t, app)[name]; installed {
			return name
		}
		tablet.run(vellum.VellumBin + " del " + name + " 2>&1 || true")
	}
	t.Fatal("no plain mod installs on the fake tablet")
	return ""
}

func fields(s string) string {
	f := strings.Fields(s)
	slices.Sort(f)
	return strings.Join(f, " ")
}

func TestPortBackendRollsBackWhenTheInterfaceCrashes(t *testing.T) {
	requireDocker(t)
	tablet, app := vellumTablet(t)
	mod := otherPlainMod(t, app, "")

	f := startBackendWith(t, tablet, "export VEMANAGER_HEALTH_WINDOW=40s; echo $$ > /sys/fs/cgroup/xochitl.service/cgroup.procs && exec /fake/appload-mock /fake/entry")
	f.send(-2, "1")
	f.event(30*time.Second, portEventHello, nil)
	f.event(time.Minute, "vellum:ready", nil)
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("daemon log:\n%s", tablet.run("tail -60 /run/vemanager/backend.log"))
		}
	})

	var planID string
	json.Unmarshal(f.call(10*time.Second, "Backend.ApplyPlan", map[string]any{
		"device": paperPro, "remove": []string{}, "upgrade": []string{}, "install": []string{mod}, "installFirst": false,
	}), &planID)
	if planID == "" {
		t.Fatal("ApplyPlan returned no plan id")
	}
	done := f.event(5*time.Minute, "plan:done", nil)
	if !strings.Contains(string(done), `"health":"checking"`) || !strings.Contains(string(done), `"snapshot":"`) {
		t.Fatalf("plan:done %s, want a snapshot and the check starting", done)
	}
	if v := modsInstalledVersions(t, app)[mod]; v == "" {
		t.Fatalf("%s was not installed by the plan", mod)
	}
	// While the check runs, no new plan starts.
	if _, callErr := f.tryCall(10*time.Second, "Backend.ApplyPlan", map[string]any{"device": paperPro, "install": []string{mod}}); !strings.Contains(string(callErr), "checking") {
		t.Errorf("a plan during the check: %s", callErr)
	}

	// The interface crashes twice after the changes, as systemd would count it.
	tablet.run("echo 2 > /run/fake-systemd/xochitl.nrestarts")
	var safety struct {
		Safety struct {
			Health  string `json:"health"`
			Message string `json:"message"`
		} `json:"safety"`
	}
	for deadline := time.Now().Add(5 * time.Minute); ; {
		data := f.event(time.Until(deadline), "plan:safety", nil)
		json.Unmarshal(data, &safety)
		if safety.Safety.Health != "rolling-back" {
			break
		}
	}
	if safety.Safety.Health != "rolled-back" {
		t.Fatalf("health %q: %s", safety.Safety.Health, safety.Safety.Message)
	}
	if v, ok := modsInstalledVersions(t, app)[mod]; ok {
		t.Errorf("%s (%s) is still installed after the rollback", mod, v)
	}
	if !strings.Contains(safety.Safety.Message, "crashed 2 times") {
		t.Errorf("message %q", safety.Safety.Message)
	}
	snaps := f.call(10*time.Second, "Backend.Snapshots")
	if !strings.Contains(string(snaps), `"reason":"pre-apply"`) {
		t.Errorf("snapshots %s", snaps)
	}
}

// With launcherctl (launcherctl-appload, launcherctl-oxide), which owns starting and stopping the interface: a restore goes through it
// and leaves its launcher running with mods, and with a launcher that replaces xochitl, automatic rollback says it cannot watch it.
func TestPortSnapshotWithLauncherctl(t *testing.T) {
	requireDocker(t)
	// As launcherTablet, on OS 3.28 (the live index's launcher packages need it; launcherTablet's fake runs 3.27).
	tablet, app := vellumTabletOn(t, "3.28.0.172")
	run := installForSystemTest(t, app, "launcherctl-appload", "launcherctl-oxide")
	if !run.result.OK {
		for _, failure := range strings.Split(run.result.Error, "ERROR: ")[1:] {
			if !unrunnableLauncherScript.MatchString(strings.TrimSpace(failure)) {
				t.Fatalf("launcher install: %s\n%s", run.result.Error, run.output)
			}
		}
	}
	tablet.run("install -m 755 /fake/launcherctl /home/root/.vellum/bin/launcherctl && /fake/write-hashtab /home/root/xovi/exthome/qt-resource-rebuilder/hashtab")
	tablet.run("/home/root/.vellum/bin/launcherctl switch-launcher appload --start")
	installPortBinaries(t, tablet)
	snapshotCmd := "HOME=/home/root /fake/entry snapshot "

	out := tablet.run(snapshotCmd + "create 2>&1")
	if !strings.Contains(out, "Took snapshot") {
		t.Fatalf("snapshot create:\n%s", out)
	}
	id := strings.Fields(out[strings.Index(out, "Took snapshot")+len("Took snapshot"):])[0]
	extra := addSomePlainMod(t, tablet, app)

	// Log launcherctl's commands (appload's launcher script itself calls xovi's start, so that is no sign of going around launcherctl).
	tablet.run(`mv /home/root/.vellum/bin/launcherctl /home/root/.vellum/bin/launcherctl.real && printf '#!/bin/bash\necho "$*" >> /tmp/launcherctl.calls\nexec /home/root/.vellum/bin/launcherctl.real "$@"\n' > /home/root/.vellum/bin/launcherctl && chmod +x /home/root/.vellum/bin/launcherctl`)
	out = tablet.run(snapshotCmd + "restore " + id + " 2>&1")
	if !strings.Contains(out, "Restored") {
		t.Fatalf("snapshot restore:\n%s", out)
	}
	if v, ok := modsInstalledVersions(t, app)[extra]; ok {
		t.Errorf("%s (%s) is still installed after the restore", extra, v)
	}
	if calls := tablet.run("cat /tmp/launcherctl.calls 2>/dev/null"); !strings.Contains(calls, "stop-launcher") || !strings.Contains(calls, "restart-launcher") {
		t.Errorf("launcherctl was asked %q; with launcherctl the restore stops and restarts the interface through it", calls)
	}
	if status := currentXochitlStatus(t, app); status.CurrentLauncher != "appload" || status.ActiveLauncher != "appload" || !status.Running || !status.XoviActive {
		t.Errorf("after the restore: %+v, want the appload launcher running with mods", status)
	}

	// A launcher that replaces xochitl and runs it with mods as its xovi app, as oxide does with oxide-xovi (oxide itself cannot run in
	// the fake): automatic rollback watches that app through launcherctl, and a restore starts it again.
	tablet.run(`cat > /home/root/.vellum/share/launcherctl/applauncher <<'LAUNCHER'
#!/bin/bash
case "$1" in
is-active) [ -f /tmp/applauncher.on ] ;;
is-enabled|enable|disable) ;;
start) touch /tmp/applauncher.on ;;
stop) rm -f /tmp/applauncher.on /tmp/xovi.app ;;
apps) echo codes.eeems.fret; echo xovi ;;
running) [ ! -f /tmp/xovi.app ] || echo xovi ;;
launch) [ "$2" != xovi ] || { touch /tmp/xovi.app; echo launch >> /tmp/xovi.calls; } ;;
close) rm -f /tmp/xovi.app; echo close >> /tmp/xovi.calls ;;
*) exit 1 ;;
esac
LAUNCHER
chmod 755 /home/root/.vellum/share/launcherctl/applauncher && /home/root/.vellum/bin/launcherctl switch-launcher applauncher --start`)
	addSomePlainMod(t, tablet, app)
	if out := tablet.run(snapshotCmd + "restore " + id + " 2>&1"); !strings.Contains(out, "Restored") {
		t.Fatalf("snapshot restore with the app launcher:\n%s", out)
	}
	if calls := tablet.run("cat /tmp/xovi.calls 2>/dev/null; ls /tmp/xovi.app 2>&1; true"); !strings.Contains(calls, "launch") || strings.Contains(calls, "No such file") {
		t.Errorf("after a restore with a launcher that runs mods as its xovi app: %q, want the xovi app started through launcherctl", calls)
	}
	f := startBackendInXochitl(t, tablet)
	f.send(-2, "1")
	f.event(30*time.Second, portEventHello, nil)
	status := f.call(10*time.Second, "Backend.SafetySettings")
	if !strings.Contains(string(status), `"launcher":"applauncher"`) || !strings.Contains(string(status), `"watchable":true`) {
		t.Errorf("safety status with a launcher that runs the xovi app: %s", status)
	}
	// Restart interface (System) restarts only the xovi app, through launcherctl.
	tablet.run("rm -f /tmp/xovi.calls; sh -c " + executor.QuoteArg(executor.RestartXochitlKeepingMods))
	if calls := tablet.run("cat /tmp/xovi.calls 2>/dev/null; ls /tmp/xovi.app 2>&1; true"); !strings.Contains(calls, "close\nlaunch") || strings.Contains(calls, "No such file") {
		t.Errorf("restart with the xovi app: %q, want it closed and launched through launcherctl", calls)
	}

}
