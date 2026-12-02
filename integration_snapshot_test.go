//go:build integration

package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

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
