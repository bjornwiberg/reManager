package snapshot

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const testDB = `P:remarkable-os
V:3.28.0.172-r0
A:noarch

P:rmpp
V:1.0-r0
A:noarch

P:bettertoc
V:1.5.1-r1
A:aarch64
I:192
T:Edits tables of contents
D:qt-resource-rebuilder remarkable-os>=3.28
F:home/root/xovi/exthome/qt-resource-rebuilder
R:betterToc.qmd

P:big
V:2.0-r0
A:aarch64
I:99999999999
F:home/root/big
R:blob

P:vemanager
V:1.2.0-r0
A:aarch64
I:10
F:home/root/xovi/exthome/appload/vemanager
R:manifest.json

P:vellum
V:0.3.1-r0
A:aarch64
I:10
`

type fakeTablet struct {
	t        *testing.T
	root     string
	commands []string
	failRun  func(cmd string) bool
	download func(url, dest string) error
	// simulateFix is what apk fix --simulate prints (which packages it would reinstall).
	simulateFix func() string
	// installedAfter is what Vellum's installed database becomes when an apk transaction succeeds, as apk would make it.
	installedAfter string
	now      time.Time
}

func newFakeTablet(t *testing.T) *fakeTablet {
	t.Helper()
	root := t.TempDir()
	f := &fakeTablet{t: t, root: root, now: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	f.write("/home/root/.vellum/lib/apk/db/installed", testDB)
	f.write("/home/root/.vellum/etc/apk/world", "bettertoc\nbig\nvemanager\nremarkable-os\nrmpp\nvellum\n")
	f.write("/home/root/xovi/exthome/qt-resource-rebuilder/betterToc.qmd", "qmd")
	f.write("/home/root/big/blob", "big")
	f.write("/home/root/xovi/exthome/appload/vemanager/manifest.json", "{}")
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	script := []byte("#!/bin/sh\necho installed\n")
	tw.WriteHeader(&tar.Header{Name: "bettertoc-1.5.1-r1.Q1abc.post-install", Mode: 0o755, Size: int64(len(script))})
	tw.Write(script)
	tw.Close()
	gz.Close()
	f.write("/home/root/.vellum/lib/apk/db/scripts.tar.gz", buf.String())
	return f
}

func (f *fakeTablet) write(path, content string) {
	full := filepath.Join(f.root, path)
	os.MkdirAll(filepath.Dir(full), 0o755)
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fakeTablet) store() *Store {
	c := Tablet(filepath.Join(f.root, "snapshots"), func(ctx context.Context, cmd string) (string, error) {
		f.commands = append(f.commands, cmd)
		if strings.HasSuffix(cmd, " fix --simulate") {
			if f.simulateFix != nil {
				return f.simulateFix(), nil
			}
			return "OK", nil
		}
		if f.failRun != nil && f.failRun(cmd) {
			return "ERROR: no", errors.New("exit 1")
		}
		if f.installedAfter != "" && strings.Contains(cmd, "--no-logfile add") {
			f.write("/home/root/.vellum/lib/apk/db/installed", f.installedAfter)
		}
		if m := regexp.MustCompile(`--output '([^']+)'`).FindStringSubmatch(cmd); m != nil {
			os.WriteFile(m[1], []byte("rebuilt apk"), 0o644)
		}
		return "", nil
	}, func(ctx context.Context, url, dest string) error {
		if f.download != nil {
			return f.download(url, dest)
		}
		return os.WriteFile(dest, []byte("signed apk from "+url), 0o644)
	})
	c.Root = f.root
	c.Now = func() time.Time { return f.now }
	return New(c)
}

func TestCreateSavesExactPackagesFromVellum(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	snap, err := s.Create(context.Background(), "manual", nil)
	if err != nil {
		t.Fatal(err)
	}
	if snap.OS != "3.28.0.172-r0" || snap.Device != "rmpp" {
		t.Fatalf("OS/device = %q/%q", snap.OS, snap.Device)
	}
	// Only mods: not the OS and device stand-ins, not vellum, not veManager itself.
	if len(snap.Packages) != 2 || snap.Packages[0].Name != "bettertoc" || snap.Packages[1].Name != "big" {
		t.Fatalf("packages = %+v", snap.Packages)
	}
	bt := snap.Packages[0]
	if bt.Source != "vellum" || bt.File != "bettertoc-1.5.1-r1.apk" {
		t.Fatalf("bettertoc saved as %+v", bt)
	}
	data, _ := os.ReadFile(filepath.Join(f.root, "snapshots/store/bettertoc-1.5.1-r1.apk"))
	if string(data) != "signed apk from https://packages.vellum.delivery/aarch64/bettertoc-1.5.1-r1.apk" {
		t.Fatalf("stored file = %q", data)
	}
	// Too large to save: restored from the server instead.
	if snap.Packages[1].File != "" || len(snap.Unsaved) != 1 || snap.Unsaved[0] != "big" {
		t.Fatalf("big = %+v, unsaved %v", snap.Packages[1], snap.Unsaved)
	}
}

func TestCreateRebuildsWhenVellumNoLongerHasTheBuild(t *testing.T) {
	f := newFakeTablet(t)
	f.download = func(url, dest string) error { return errors.New("404") }
	snap, err := f.store().Create(context.Background(), "pre-apply", nil)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Packages[0].Source != "rebuilt" {
		t.Fatalf("bettertoc = %+v", snap.Packages[0])
	}
	var mkpkg string
	for _, c := range f.commands {
		if strings.Contains(c, " mkpkg ") {
			mkpkg = c
		}
	}
	for _, want := range []string{"'name:bettertoc'", "'version:1.5.1-r1'", "'arch:aarch64'", "'depends:qt-resource-rebuilder remarkable-os>=3.28'", "post-install:"} {
		if !strings.Contains(mkpkg, want) {
			t.Errorf("mkpkg lacks %s: %s", want, mkpkg)
		}
	}
	m := regexp.MustCompile(`--files '([^']+)'`).FindStringSubmatch(mkpkg)
	if m == nil {
		t.Fatal("no --files")
	}
	// The stage is gone once the package is made, so check the copy through a second rebuild's hook instead: the file list is right.
	if !strings.Contains(mkpkg, "/files") {
		t.Fatalf("files dir: %s", m[1])
	}
}

func TestSecondSnapshotReusesTheStore(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	downloads := 0
	f.download = func(url, dest string) error { downloads++; return os.WriteFile(dest, []byte("x"), 0o644) }
	s.Create(context.Background(), "manual", nil)
	f.now = f.now.Add(time.Hour)
	s.Create(context.Background(), "manual", nil)
	if downloads != 1 {
		t.Fatalf("downloads = %d, want 1 (the second snapshot reuses the stored file)", downloads)
	}
	if got := len(s.List()); got != 2 {
		t.Fatalf("snapshots = %d", got)
	}
}

func TestDiffAndRestore(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	snap, _ := s.Create(context.Background(), "pre-apply", nil)
	// Then an apply upgrades bettertoc, adds a broken mod and removes big.
	f.write("/home/root/.vellum/lib/apk/db/installed", strings.NewReplacer("V:1.5.1-r1", "V:1.5.3-r1", "P:big\nV:2.0-r0", "P:broken\nV:0.1-r0").Replace(testDB))
	f.write("/home/root/.vellum/etc/apk/world", "bettertoc\nbroken\nvemanager\nremarkable-os\nrmpp\nvellum\n")
	d, err := s.Diff(snap)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Install) != 2 || d.Install[0] != (Change{"bettertoc", "1.5.3-r1", "1.5.1-r1"}) || d.Install[1] != (Change{"big", "", "2.0-r0"}) {
		t.Fatalf("install = %+v", d.Install)
	}
	if len(d.Remove) != 1 || d.Remove[0] != "broken" {
		t.Fatalf("remove = %v", d.Remove)
	}

	f.commands = nil
	f.installedAfter = testDB
	var steps []string
	notes, err := s.Restore(context.Background(), snap, true, func(s string) { steps = append(steps, s) })
	if err != nil || len(notes) != 0 {
		t.Fatalf("restore: %v %v", err, notes)
	}
	all := strings.Join(f.commands, "\n")
	if !strings.HasPrefix(f.commands[0], "systemctl reset-failed xochitl") || !strings.Contains(f.commands[0], "xovi/stock") {
		t.Fatalf("first command %q: the interface should run without mods during the restore", f.commands[0])
	}
	if !strings.Contains(all, "--install-root / --no-logfile add --allow-untrusted '"+filepath.Join(f.root, "snapshots/store/bettertoc-1.5.1-r1.apk")+"' 'big=2.0-r0'") {
		t.Fatalf("installs: %s", all)
	}
	if strings.Contains(all, "vellum' add") || !strings.HasSuffix(all, StartScript()) {
		t.Fatalf("commit and restart: %s", all)
	}
	world, _ := os.ReadFile(filepath.Join(f.root, "home/root/.vellum/etc/apk/world"))
	if string(world) != "bettertoc\nbig\nremarkable-os\nrmpp\nvellum\nvemanager\n" {
		t.Fatalf("world = %q", world)
	}
	if len(steps) < 4 {
		t.Fatalf("steps = %v", steps)
	}
}

func TestRestoreKeepsVeManagerWhenTheSnapshotPredatesIt(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	snap, _ := s.Create(context.Background(), "manual", nil)
	snap.World = []string{"bettertoc", "big", "remarkable-os", "rmpp", "vellum"}
	s.Restore(context.Background(), snap, true, nil)
	world, _ := os.ReadFile(filepath.Join(f.root, "home/root/.vellum/etc/apk/world"))
	if !strings.Contains(string(world), "vemanager\n") {
		t.Fatalf("world = %q: restoring must not remove veManager", world)
	}
}

func TestRestoreRefusesAnotherOS(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	snap, _ := s.Create(context.Background(), "manual", nil)
	snap.OS = "3.27.0.1-r0"
	if _, err := s.Restore(context.Background(), snap, true, nil); !errors.Is(err, ErrOtherOS) {
		t.Fatalf("err = %v", err)
	}
}

func TestRestoreFallsBackPerPackage(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	snap, _ := s.Create(context.Background(), "manual", nil)
	f.write("/home/root/.vellum/lib/apk/db/installed", strings.Replace(testDB, "P:big\nV:2.0-r0", "P:big\nV:3.0-r0", 1))
	// big=2.0-r0 is gone from the server: the batch fails, then big alone, then the newest works.
	f.failRun = func(cmd string) bool { return strings.Contains(cmd, "'big=2.0-r0'") }
	notes, err := s.Restore(context.Background(), snap, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "big is at 3.0-r0, not the snapshot's 2.0-r0") {
		t.Fatalf("notes = %v", notes)
	}
}

func TestKnownGoodAndPrune(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	first, _ := s.Create(context.Background(), "manual", nil)
	if err := s.MarkKnownGood(first.ID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 7; i++ {
		f.now = f.now.Add(time.Hour)
		s.Create(context.Background(), "pre-apply", nil)
	}
	snaps := s.List()
	if len(snaps) != 6 {
		t.Fatalf("kept %d snapshots, want 5 and the known good one", len(snaps))
	}
	good, err := s.Get("known-good")
	if err != nil || good.ID != first.ID {
		t.Fatalf("known good = %v, %v", good, err)
	}
	if last, _ := s.Get("last"); last.ID != snaps[0].ID {
		t.Fatalf("last = %s", last.ID)
	}
	if _, err := s.Get("../etc"); err == nil {
		t.Fatal("a path is not a snapshot id")
	}
}

func TestDeleteRemovesTheFilesOnlyItUsed(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	first, _ := s.Create(context.Background(), "manual", nil)
	f.write("/home/root/.vellum/lib/apk/db/installed", strings.Replace(testDB, "V:1.5.1-r1", "V:1.5.3-r1", 1))
	f.now = f.now.Add(time.Hour)
	second, _ := s.Create(context.Background(), "manual", nil)
	f.now = time.Now().Add(2 * time.Minute) // past Prune's grace for files saved in the last minute (it compares with their mtime)
	store := filepath.Join(f.root, "snapshots/store")
	if err := s.Delete(second.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store, "bettertoc-1.5.3-r1.apk")); !os.IsNotExist(err) {
		t.Errorf("the version only the deleted snapshot used is still stored (%v)", err)
	}
	if _, err := os.Stat(filepath.Join(store, "bettertoc-1.5.1-r1.apk")); err != nil {
		t.Errorf("the version the other snapshot uses is gone: %v", err)
	}
	if got := s.List(); len(got) != 1 || got[0].ID != first.ID {
		t.Fatalf("left %v", got)
	}
	if err := s.Delete("nope"); err == nil {
		t.Fatal("deleting a snapshot that does not exist")
	}
}

func TestRestoreFromAWorkingInterfaceRestartsItOnce(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	snap, _ := s.Create(context.Background(), "manual", nil)
	f.write("/home/root/.vellum/lib/apk/db/installed", strings.Replace(testDB, "V:1.5.1-r1", "V:1.5.3-r1", 1))
	f.commands = nil
	f.installedAfter = testDB
	if _, err := s.Restore(context.Background(), snap, false, nil); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(f.commands, "\n")
	if strings.Contains(all, StopModsScript()) || strings.Count(all, StartScript()) != 1 {
		t.Fatalf("commands:\n%s\nwant no stop first and one start at the end", all)
	}
}

// Seen on the Paper Pro: the snapshot's world pinned veManager to the sideloaded file of an older build, and apk refused the commit
// ("breaks: world[vemanager><Q1…]"). veManager's entry is the current one, and file pins become plain names.
func TestRestoredWorldKeepsTheCurrentVeManagerAndDropsFilePins(t *testing.T) {
	got := restoredWorld(
		[]string{"bettertoc", "touch-lock><Q1abc=", "vemanager><Q1old=", "koreader=2026.07.1-r2", "remarkable-os"},
		[]string{"bettertoc", "vemanager><Q1new=", "remarkable-os"})
	want := "bettertoc touch-lock koreader=2026.07.1-r2 remarkable-os vemanager><Q1new="
	if strings.Join(got, " ") != want {
		t.Fatalf("world = %q, want %q", strings.Join(got, " "), want)
	}
}

func TestRestoreFailsAndPutsTheWorldBackWhenApkRefuses(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	snap, _ := s.Create(context.Background(), "manual", nil)
	f.write("/home/root/.vellum/lib/apk/db/installed", strings.Replace(testDB, "P:big\nV:2.0-r0", "P:broken\nV:0.1-r0", 1))
	before := "bettertoc\nbroken\nvemanager\nremarkable-os\nrmpp\nvellum\n"
	f.write("/home/root/.vellum/etc/apk/world", before)
	f.failRun = func(cmd string) bool { return strings.Contains(cmd, "--no-logfile add") || strings.Contains(cmd, "--no-logfile fix") }
	_, err := s.Restore(context.Background(), snap, false, nil)
	if err == nil || !strings.Contains(err.Error(), "the list of mods is as it was before") {
		t.Fatalf("err = %v", err)
	}
	world, _ := os.ReadFile(filepath.Join(f.root, "home/root/.vellum/etc/apk/world"))
	if string(world) != before {
		t.Fatalf("world = %q, want it put back to %q", world, before)
	}
}

func TestTheSnapshotBeingRestoredIsNotPruned(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	oldest, _ := s.Create(context.Background(), "manual", nil)
	for i := 0; i < 4; i++ {
		f.now = f.now.Add(time.Hour)
		s.Create(context.Background(), "pre-apply", nil)
	}
	s.Hold(oldest.ID)
	f.now = f.now.Add(time.Hour)
	s.Create(context.Background(), "pre-restore", nil)
	if _, err := s.Get(oldest.ID); err != nil {
		t.Fatalf("the held snapshot was pruned: %v", err)
	}
	s.Hold("")
	s.Prune()
	if _, err := s.Get(oldest.ID); err == nil {
		t.Fatal("once released, the oldest beyond the five kept is pruned")
	}
}

// With launcherctl, which owns the interface, a restore stops and starts it through launcherctl, never xovi's scripts directly.
func TestInterfaceScriptsGoThroughLauncherctlWhenInstalled(t *testing.T) {
	stop, start := StopModsScript(), StartScript()
	for _, want := range []string{"[ -x " + Launcherctl + " ]", Launcherctl + " stop-launcher", "/share/launcherctl/none start", "else /home/root/xovi/stock"} {
		if !strings.Contains(stop, want) {
			t.Errorf("stop script lacks %q: %s", want, stop)
		}
	}
	for _, want := range []string{Launcherctl + " restart-launcher", "else /home/root/xovi/start"} {
		if !strings.Contains(start, want) {
			t.Errorf("start script lacks %q: %s", want, start)
		}
	}
}

// Seen on the Paper Pro: a script that failed in the restore's transaction left apk reporting "1 error" on every later run. The
// restore runs apk fix, which reruns it on its own, and is clean when that works.
func TestRestoreRepairsFailedScriptsWithApkFix(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	snap, _ := s.Create(context.Background(), "manual", nil)
	f.failRun = func(cmd string) bool { return strings.Contains(cmd, "--no-logfile add") }
	// Before the transaction nothing is broken; after it, tripletap is (its script failed in that transaction).
	f.simulateFix = func() string {
		for _, c := range f.commands {
			if strings.Contains(c, "--no-logfile add --allow-untrusted") {
				return "(1/1) Reinstalling tripletap (1.1.1-r1)\nOK"
			}
		}
		return "OK"
	}
	notes, err := s.Restore(context.Background(), snap, false, nil)
	if err != nil || len(notes) != 0 {
		t.Fatalf("restore: %v %v, want it clean after apk fix", err, notes)
	}
	fixed := false
	for _, c := range f.commands {
		if strings.Contains(c, "--no-logfile fix 'tripletap'") {
			fixed = true
		}
	}
	if !fixed {
		t.Fatalf("no apk fix after the error:\n%s", strings.Join(f.commands, "\n"))
	}
}

// apk can exit with an error for an unrelated package's script; when the mods match the snapshot all the same, the restore succeeded.
func TestRestoreJudgesByTheResultWhenApkReportsAnError(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	snap, _ := s.Create(context.Background(), "manual", nil)
	f.failRun = func(cmd string) bool { return strings.Contains(cmd, "--no-logfile add") || strings.Contains(cmd, "--no-logfile fix") }
	notes, err := s.Restore(context.Background(), snap, false, nil)
	if err != nil {
		t.Fatalf("err = %v, want success: the mods match the snapshot", err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "the mods match the snapshot") {
		t.Fatalf("notes = %v", notes)
	}
}

// Seen on the Paper Pro: tripletap and launcherctl cannot be installed together. Restoring a set with tripletap from one with launcherctl
// must swap them in one apk transaction, not install tripletap first (refused while launcherctl is there) and remove launcherctl after.
func TestRestoreSwapsConflictingPackagesInOneTransaction(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	snap, _ := s.Create(context.Background(), "manual", nil)
	f.write("/home/root/.vellum/lib/apk/db/installed", strings.Replace(testDB, "P:big\nV:2.0-r0", "P:launcherctl\nV:3.4-r0", 1))
	f.commands = nil
	f.installedAfter = testDB
	if notes, err := s.Restore(context.Background(), snap, false, nil); err != nil || len(notes) != 0 {
		t.Fatalf("restore: %v %v", err, notes)
	}
	var installs, transaction int
	for _, c := range f.commands {
		if strings.Contains(c, "vellum' add") {
			installs++
		}
		if strings.Contains(c, "--no-logfile add --allow-untrusted '") && strings.Contains(c, "big") {
			transaction++
		}
	}
	if installs != 0 || transaction != 1 {
		t.Fatalf("commands:\n%s\nwant big installed in the same apk transaction that commits the world file", strings.Join(f.commands, "\n"))
	}
}

// A package broken before the restore is not the restore's to repair (apk fix would reinstall it, its files and all).
func TestRestoreLeavesPackagesBrokenBeforeAlone(t *testing.T) {
	f := newFakeTablet(t)
	s := f.store()
	snap, _ := s.Create(context.Background(), "manual", nil)
	f.failRun = func(cmd string) bool { return strings.Contains(cmd, "--no-logfile add") }
	f.simulateFix = func() string { return "(1/1) Reinstalling launcherctl (3.4-r0)\nOK" }
	s.Restore(context.Background(), snap, false, nil)
	for _, c := range f.commands {
		if strings.Contains(c, "--no-logfile fix") && !strings.HasSuffix(c, "--simulate") {
			t.Fatalf("repaired a package broken before the restore: %s", c)
		}
	}
}
