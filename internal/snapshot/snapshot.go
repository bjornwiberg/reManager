// Package snapshot keeps veManager's known good sets of mods on the tablet: which Vellum packages were installed, at which versions,
// with the package files needed to put exactly that set back. See docs/port/M7-snapshots.md.
//
// A snapshot saves each installed package's file into a store shared by all snapshots: the signed file from Vellum's server for that
// exact version (Vellum keeps old versions there, but not on the tablet: it empties its cache after every install), or, when that build
// is gone or the server cannot be reached, a package rebuilt from the installed files with apk mkpkg. Restoring installs the saved files,
// puts the snapshot's world file back and lets apk remove what the snapshot did not have.
package snapshot

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Runner runs a shell script on the tablet and returns its combined output.
type Runner func(ctx context.Context, script string) (string, error)

// Downloader saves url to dest.
type Downloader func(ctx context.Context, url, dest string) error

// Config says where things are. Paths are absolute on the tablet; Root prefixes them for reading files (tests use a temporary root).
type Config struct {
	Dir        string // where snapshots and the package store live
	Root       string // filesystem root the installed files are read from ("/" on the tablet)
	VellumRoot string // Vellum's apk root
	Vellum     string // the vellum command
	Apk        string // Vellum's apk (apk.vellum), for mkpkg and committing the world file
	Repo       string // Vellum's package server
	MaxTotal   int64  // the store's size limit; a package that does not fit is not saved, and a restore takes it from the server
	Keep       int    // snapshots kept apart from the known good one
	Run        Runner
	Download   Downloader
	Now        func() time.Time
}

// Tablet is the configuration on a reMarkable, with dir for the snapshots.
func Tablet(dir string, run Runner, download Downloader) Config {
	return Config{
		Dir:        dir,
		Root:       "/",
		VellumRoot: "/home/root/.vellum",
		Vellum:     "/home/root/.vellum/bin/vellum",
		Apk:        "/home/root/.vellum/bin/apk.vellum",
		Repo:       "https://packages.vellum.delivery",
		MaxTotal:   DefaultLimit,
		Keep:       5,
		Run:        run,
		Download:   download,
		Now:        time.Now,
	}
}

// Launcherctl is oxide's launcher switch, which Vellum installs with launcherctl-appload or launcherctl-oxide. When it is there, it
// owns starting and stopping the interface, so veManager goes through it rather than xovi's scripts.
const (
	Launcherctl   = "/home/root/.vellum/bin/launcherctl"
	launcherShare = "/home/root/.vellum/share/launcherctl"
)

// StopModsScript starts the interface without mods, so a broken mod cannot crash it: with launcherctl, the current launcher is stopped
// and stock xochitl started (what launcherctl's own failure handler does), without it xovi's stock script.
func StopModsScript() string {
	return fmt.Sprintf("systemctl reset-failed xochitl 2>/dev/null; if [ -x %[1]s ]; then %[1]s stop-launcher; %[2]s/none start; else /home/root/xovi/stock; fi",
		Launcherctl, launcherShare)
}

// StartScript (re)starts the interface as the tablet is set up: with launcherctl, the launcher it has chosen (restart-launcher also
// stops stock xochitl started by StopModsScript), without it xochitl with mods through xovi's start script.
func StartScript() string {
	return fmt.Sprintf("systemctl reset-failed xochitl 2>/dev/null; if [ -x %[1]s ]; then %[1]s restart-launcher; else /home/root/xovi/start; fi", Launcherctl)
}

// DefaultLimit is the store's default size limit.
const DefaultLimit = 500 << 20

// Self is veManager's own package: a restore never removes or changes it, so it cannot take itself away mid-restore.
const Self = "vemanager"

// Package is one installed package in a snapshot.
type Package struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// File is the saved package in the store, or empty when it was not saved (too large, or neither downloadable nor rebuildable).
	File string `json:"file,omitempty"`
	// Source is how File was made: "vellum" (the signed file from Vellum's server) or "rebuilt" (from the installed files).
	Source string `json:"source,omitempty"`
}

// Snapshot is a set of installed packages at one moment.
type Snapshot struct {
	ID        string    `json:"id"`
	Created   time.Time `json:"created"`
	Reason    string    `json:"reason"` // pre-apply, pre-restore, manual, known-good
	OS        string    `json:"os"`     // remarkable-os version
	Device    string    `json:"device"` // the device package (rmpp, rm2, …)
	World     []string  `json:"world"`
	Packages  []Package `json:"packages"`
	KnownGood bool      `json:"knownGood"`
	// Unsaved names packages that could not be saved; a restore takes them from Vellum's server, possibly as a newer build.
	Unsaved []string `json:"unsaved,omitempty"`
}

// Diff is what restoring a snapshot changes.
type Diff struct {
	Install []Change `json:"install"` // missing or at another version
	Remove  []string `json:"remove"`  // installed now, not in the snapshot
}

// Change is a package to install at the snapshot's version.
type Change struct {
	Name string `json:"name"`
	From string `json:"from,omitempty"` // the version installed now, if any
	To   string `json:"to"`
}

// Empty reports whether restoring changes nothing.
func (d Diff) Empty() bool { return len(d.Install) == 0 && len(d.Remove) == 0 }

// Store is the snapshots on the tablet.
type Store struct {
	c Config
	// held is a snapshot Prune keeps whatever its age: the one being restored, while the snapshot taken just before is made.
	held string
}

// Hold keeps the snapshot id from being pruned until Hold("").
func (s *Store) Hold(id string) { s.held = id }

func New(c Config) *Store { return &Store{c: c} }

func (s *Store) storeDir() string { return filepath.Join(s.c.Dir, "store") }

func (s *Store) host(path string) string { return filepath.Join(s.c.Root, path) }

// devicePackages are the virtual packages Vellum keeps in its local repository for the tablet's model.
var devicePackages = map[string]bool{"rm1": true, "rm2": true, "rmpp": true, "rmppm": true, "rmppure": true}

// managed reports whether a package is restored at all: not the OS and device stand-ins from Vellum's local repository, not Vellum
// itself (vellum update handles it), not veManager.
func managed(name string) bool {
	return name != "remarkable-os" && !devicePackages[name] && name != "vellum" && !strings.HasPrefix(name, "vellum-") && name != Self
}

// installed reads Vellum's installed database.
func (s *Store) installed() ([]installedPackage, error) {
	data, err := os.ReadFile(s.host(filepath.Join(s.c.VellumRoot, "lib/apk/db/installed")))
	if err != nil {
		return nil, fmt.Errorf("reading Vellum's installed packages: %w", err)
	}
	return parseInstalled(string(data)), nil
}

func (s *Store) world() ([]string, error) {
	data, err := os.ReadFile(s.host(filepath.Join(s.c.VellumRoot, "etc/apk/world")))
	if err != nil {
		return nil, fmt.Errorf("reading Vellum's world file: %w", err)
	}
	return strings.Fields(string(data)), nil
}

// Create takes a snapshot of what is installed now.
func (s *Store) Create(ctx context.Context, reason string, progress func(string)) (*Snapshot, error) {
	if progress == nil {
		progress = func(string) {}
	}
	pkgs, err := s.installed()
	if err != nil {
		return nil, err
	}
	world, err := s.world()
	if err != nil {
		return nil, err
	}
	now := s.c.Now().UTC()
	snap := &Snapshot{ID: now.Format("20060102T150405.000Z") + "-" + reason, Created: now, Reason: reason, World: world, KnownGood: reason == "known-good"}
	if err := os.MkdirAll(s.storeDir(), 0o700); err != nil {
		return nil, err
	}
	scripts := s.scripts()
	for _, p := range pkgs {
		switch {
		case p.name == "remarkable-os":
			snap.OS = p.version
		case devicePackages[p.name]:
			snap.Device = p.name
		}
		if !managed(p.name) {
			continue
		}
		entry := Package{Name: p.name, Version: p.version}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		file, source := s.save(ctx, p, scripts, progress)
		entry.File, entry.Source = file, source
		if file == "" {
			snap.Unsaved = append(snap.Unsaved, p.name)
		}
		snap.Packages = append(snap.Packages, entry)
	}
	if err := s.write(snap); err != nil {
		return nil, err
	}
	s.Prune()
	return snap, nil
}

// save makes sure the store has p's file and returns its name and how it was made.
func (s *Store) save(ctx context.Context, p installedPackage, scripts map[string][]scriptFile, progress func(string)) (string, string) {
	file := p.name + "-" + p.version + ".apk"
	path := filepath.Join(s.storeDir(), file)
	if source, err := os.ReadFile(path + ".source"); err == nil {
		if _, err := os.Stat(path); err == nil {
			return file, strings.TrimSpace(string(source))
		}
	}
	if p.installedSize > s.c.MaxTotal {
		return "", ""
	}
	if s.storeSize()+p.installedSize > s.c.MaxTotal {
		s.Prune()
		if s.storeSize()+p.installedSize > s.c.MaxTotal {
			return "", ""
		}
	}
	tmp := path + ".part"
	defer os.Remove(tmp)
	progress("Saving " + p.name + " " + p.version)
	if s.c.Download != nil && p.arch != "" {
		url := fmt.Sprintf("%s/%s/%s", strings.TrimRight(s.c.Repo, "/"), p.arch, file)
		if err := s.c.Download(ctx, url, tmp); err == nil {
			if os.Rename(tmp, path) == nil {
				os.WriteFile(path+".source", []byte("vellum"), 0o600)
				return file, "vellum"
			}
		}
	}
	if err := s.rebuild(ctx, p, scripts[p.name+"-"+p.version], tmp); err == nil {
		if os.Rename(tmp, path) == nil {
			os.WriteFile(path+".source", []byte("rebuilt"), 0o600)
			return file, "rebuilt"
		}
	}
	return "", ""
}

// rebuild packs p's installed files, metadata and scripts into an unsigned package with apk mkpkg.
func (s *Store) rebuild(ctx context.Context, p installedPackage, scripts []scriptFile, out string) error {
	stage, err := os.MkdirTemp(s.c.Dir, "rebuild-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	files := filepath.Join(stage, "files")
	if err := os.MkdirAll(files, 0o755); err != nil {
		return err
	}
	for _, dir := range p.dirs {
		if err := os.MkdirAll(filepath.Join(files, dir), 0o755); err != nil {
			return err
		}
	}
	for _, f := range p.files {
		if err := copyPath(s.host(f), filepath.Join(files, f)); err != nil {
			return fmt.Errorf("copying %s: %w", f, err)
		}
	}
	args := []string{shellQuote(s.c.Apk), "mkpkg", "--files", shellQuote(files), "--output", shellQuote(out)}
	for _, info := range p.info() {
		args = append(args, "--info", shellQuote(info))
	}
	for _, sc := range scripts {
		path := filepath.Join(stage, sc.kind)
		if err := os.WriteFile(path, sc.data, 0o755); err != nil {
			return err
		}
		args = append(args, "--script", shellQuote(sc.kind+":"+path))
	}
	if outText, err := s.c.Run(ctx, strings.Join(args, " ")); err != nil {
		return fmt.Errorf("apk mkpkg: %v: %s", err, strings.TrimSpace(outText))
	}
	return nil
}

type scriptFile struct {
	kind string
	data []byte
}

// scripts reads the installed packages' scripts from Vellum's scripts.tar.gz, keyed by name-version. Entries are named
// <name>-<version>.<checksum>.<kind>.
func (s *Store) scripts() map[string][]scriptFile {
	result := map[string][]scriptFile{}
	f, err := os.Open(s.host(filepath.Join(s.c.VellumRoot, "lib/apk/db/scripts.tar.gz")))
	if err != nil {
		return result
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return result
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		parts := strings.Split(h.Name, ".")
		if len(parts) < 3 {
			continue
		}
		kind := parts[len(parts)-1]
		if !validScript[kind] {
			continue
		}
		key := strings.Join(parts[:len(parts)-2], ".")
		data, err := io.ReadAll(tr)
		if err != nil {
			break
		}
		result[key] = append(result[key], scriptFile{kind, data})
	}
	return result
}

var validScript = map[string]bool{"pre-install": true, "post-install": true, "pre-deinstall": true, "post-deinstall": true, "pre-upgrade": true, "post-upgrade": true}

// List returns the snapshots, newest first.
func (s *Store) List() []*Snapshot {
	entries, _ := os.ReadDir(s.c.Dir)
	var snaps []*Snapshot
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "store" || strings.HasPrefix(e.Name(), "rebuild-") {
			continue
		}
		if snap, err := s.Get(e.Name()); err == nil {
			snaps = append(snaps, snap)
		}
	}
	sort.Slice(snaps, func(i, j int) bool { return snaps[i].Created.After(snaps[j].Created) })
	return snaps
}

// Get reads one snapshot. "known-good" and "last" name the newest known good snapshot and the newest snapshot.
func (s *Store) Get(id string) (*Snapshot, error) {
	switch id {
	case "known-good", "last":
		for _, snap := range s.List() {
			if id == "last" || snap.KnownGood {
				return snap, nil
			}
		}
		return nil, fmt.Errorf("there is no %s snapshot", strings.ReplaceAll(id, "-", " "))
	}
	if id == "" || strings.ContainsAny(id, "/\\") || id == "store" {
		return nil, fmt.Errorf("no snapshot %q", id)
	}
	data, err := os.ReadFile(filepath.Join(s.c.Dir, id, "snapshot.json"))
	if err != nil {
		return nil, fmt.Errorf("no snapshot %q", id)
	}
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, fmt.Errorf("snapshot %q is damaged: %w", id, err)
	}
	return &snap, nil
}

func (s *Store) write(snap *Snapshot) error {
	dir := filepath.Join(s.c.Dir, snap.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "snapshot.json.tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "snapshot.json"))
}

// MarkKnownGood makes a snapshot the known good one (the others stop being known good).
func (s *Store) MarkKnownGood(id string) error {
	target, err := s.Get(id)
	if err != nil {
		return err
	}
	for _, snap := range s.List() {
		want := snap.ID == target.ID
		if snap.KnownGood != want {
			snap.KnownGood = want
			if err := s.write(snap); err != nil {
				return err
			}
		}
	}
	return nil
}

// Delete removes a snapshot, and the stored files no other snapshot uses.
func (s *Store) Delete(id string) error {
	snap, err := s.Get(id)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(s.c.Dir, snap.ID)); err != nil {
		return err
	}
	s.Prune()
	return nil
}

// Prune keeps the newest Keep snapshots and the known good one, and deletes stored files no snapshot uses.
func (s *Store) Prune() {
	kept := 0
	used := map[string]bool{}
	for _, snap := range s.List() {
		if !snap.KnownGood && snap.ID != s.held {
			if kept >= s.c.Keep {
				os.RemoveAll(filepath.Join(s.c.Dir, snap.ID))
				continue
			}
			kept++
		}
		for _, p := range snap.Packages {
			if p.File != "" {
				used[p.File] = true
			}
		}
	}
	entries, _ := os.ReadDir(s.storeDir())
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".source")
		if strings.HasSuffix(name, ".part") || !used[name] {
			// Files saved for a snapshot being created right now are used by none yet; leave the newest minute alone.
			if info, err := e.Info(); err == nil && s.c.Now().Sub(info.ModTime()) < time.Minute {
				continue
			}
			os.Remove(filepath.Join(s.storeDir(), e.Name()))
		}
	}
}

// Usage is how much the store holds now, and how much saving every installed mod once would take: their installed size, an upper
// bound, as package files are compressed.
type Usage struct {
	Used   int64 `json:"used"`
	Needed int64 `json:"needed"`
	Mods   int   `json:"mods"`
	Limit  int64 `json:"limit"`
}

func (s *Store) Usage() Usage {
	u := Usage{Used: s.storeSize(), Limit: s.c.MaxTotal}
	if pkgs, err := s.installed(); err == nil {
		for _, p := range pkgs {
			if managed(p.name) {
				u.Needed += p.installedSize
				u.Mods++
			}
		}
	}
	return u
}

func (s *Store) storeSize() int64 {
	var total int64
	entries, _ := os.ReadDir(s.storeDir())
	for _, e := range entries {
		if info, err := e.Info(); err == nil {
			total += info.Size()
		}
	}
	return total
}

// Diff is what restoring snap would change now.
func (s *Store) Diff(snap *Snapshot) (Diff, error) {
	pkgs, err := s.installed()
	if err != nil {
		return Diff{}, err
	}
	current := map[string]string{}
	for _, p := range pkgs {
		current[p.name] = p.version
	}
	var d Diff
	want := map[string]bool{}
	for _, p := range snap.Packages {
		if !managed(p.Name) {
			continue
		}
		want[p.Name] = true
		if v, ok := current[p.Name]; !ok || v != p.Version {
			d.Install = append(d.Install, Change{Name: p.Name, From: v, To: p.Version})
		}
	}
	for _, p := range pkgs {
		if managed(p.name) && !want[p.name] {
			d.Remove = append(d.Remove, p.name)
		}
	}
	sort.Strings(d.Remove)
	return d, nil
}

// ErrOtherOS is returned when a snapshot was taken on another OS version or model, whose packages may not suit this one.
var ErrOtherOS = errors.New("this snapshot was taken on another OS version or model")

// Restore puts snap's set of packages back and starts the interface with mods at the end. With stopFirst the interface is started
// without mods first, so a broken mod cannot crash it meanwhile (a rollback, or a restore over SSH when it does not come up); without,
// the interface keeps running until that one restart (a restore asked for in veManager, from a working interface). Notes lists what was
// not restored exactly.
func (s *Store) Restore(ctx context.Context, snap *Snapshot, stopFirst bool, progress func(string)) (notes []string, err error) {
	if progress == nil {
		progress = func(string) {}
	}
	pkgs, err := s.installed()
	if err != nil {
		return nil, err
	}
	for _, p := range pkgs {
		if (p.name == "remarkable-os" && p.version != snap.OS) || (devicePackages[p.name] && snap.Device != "" && p.name != snap.Device) {
			return nil, ErrOtherOS
		}
	}
	diff, err := s.Diff(snap)
	if err != nil {
		return nil, err
	}

	if stopFirst {
		progress("Starting the interface without mods")
		s.c.Run(ctx, StopModsScript())
	}

	// One apk transaction: the snapshot's world file, with the saved files (or name=version from Vellum's server for packages not saved)
	// given to the same add, so apk installs the exact versions, removes what the snapshot did not have, and swaps packages that conflict
	// (launcherctl and tripletap cannot be installed together) in one go. Then the pins the arguments added to the world file are dropped
	// with a second commit, which changes nothing else.
	var args, names []string
	for _, c := range diff.Install {
		arg := shellQuote(c.Name + "=" + c.To)
		for _, p := range snap.Packages {
			if p.Name == c.Name && p.File != "" {
				if f := filepath.Join(s.storeDir(), p.File); fileExists(f) {
					arg = shellQuote(f)
				}
			}
		}
		args = append(args, arg)
		names = append(names, shellQuote(c.Name))
	}
	progress("Putting back the snapshot's list of mods")
	worldPath := s.host(filepath.Join(s.c.VellumRoot, "etc/apk/world"))
	before, err := os.ReadFile(worldPath)
	if err != nil {
		return notes, err
	}
	world := []byte(strings.Join(restoredWorld(snap.World, strings.Fields(string(before))), "\n") + "\n")
	if err := writeFile(worldPath, world); err != nil {
		return notes, err
	}
	steps := []string{}
	if len(diff.Install) > 0 {
		steps = append(steps, fmt.Sprintf("Installing %d %s at the snapshot's versions", len(diff.Install), plural(len(diff.Install), "mod", "mods")))
	}
	if len(diff.Remove) > 0 {
		steps = append(steps, fmt.Sprintf("removing %d the snapshot did not have", len(diff.Remove)))
	}
	if len(steps) > 0 {
		progress(strings.Join(steps, ", "))
	}
	apk := fmt.Sprintf("%s --root %s --install-root / --no-logfile add --allow-untrusted", shellQuote(s.c.Apk), shellQuote(s.c.VellumRoot))
	fix := strings.Replace(apk, " add --allow-untrusted", " fix", 1)
	brokenBefore := s.broken(ctx, fix)
	// Exact versions first; if one cannot be had (gone from the server, not saved), the newest of it rather than nothing.
	out, err := s.c.Run(ctx, strings.TrimSpace(apk+" "+strings.Join(args, " ")))
	if err != nil && len(args) > 0 {
		out, err = s.c.Run(ctx, apk+" "+strings.Join(names, " "))
	}
	writeFile(worldPath, world)
	if out2, err2 := s.c.Run(ctx, apk); err == nil {
		err, out = err2, out2
	}
	// Scripts of packages removed and installed in one transaction can get in each other's way (seen on the Paper Pro: launcherctl's
	// removal and tripletap's install, both remounting the root filesystem). apk then flags the package and reports "1 error" on every
	// later run, so a later install or removal fails. apk fix reruns their scripts in a transaction of their own.
	// Only packages this restore left broken: ones broken before are not the restore's to touch.
	if err != nil {
		var repair []string
		for _, name := range s.broken(ctx, fix) {
			if !slices.Contains(brokenBefore, name) {
				repair = append(repair, shellQuote(name))
			}
		}
		if len(repair) > 0 {
			progress("Repairing packages whose install scripts failed")
			if out2, err2 := s.c.Run(ctx, fix+" "+strings.Join(repair, " ")); err2 == nil {
				err, out = nil, out2
			}
		}
	}

	// Judged by the result: apk can exit with an error for an unrelated package's script while the set came out right.
	after, derr := s.Diff(snap)
	if derr != nil {
		return notes, derr
	}
	if len(after.Remove) > 0 || (err != nil && !after.Empty()) {
		writeFile(worldPath, before)
		s.c.Run(ctx, apk)
		s.c.Run(ctx, StartScript())
		return notes, fmt.Errorf("Vellum could not apply the snapshot (%s); the list of mods is as it was before", strings.TrimSpace(lastLines(out, 3)))
	}
	for _, c := range after.Install {
		if c.From == "" {
			notes = append(notes, c.Name+" could not be installed")
		} else {
			notes = append(notes, fmt.Sprintf("%s is at %s, not the snapshot's %s (that version could not be had)", c.Name, c.From, c.To))
		}
	}
	if err != nil {
		notes = append(notes, "Vellum reported a problem, but the mods match the snapshot: "+strings.TrimSpace(lastLines(out, 2)))
	}

	progress("Restarting the interface with mods")
	s.c.Run(ctx, StartScript())
	return notes, nil
}

// restoredWorld is the snapshot's world file as it can be committed now. veManager's own entry is the current one, whatever the
// snapshot had (it is never restored, and a restore must not remove it). Pins to a file (name><Q1…, from installing a .apk) become the
// plain name: the saved file is not byte for byte the one pinned, and the version it installed stays as long as nothing asks for another.
func restoredWorld(snapWorld, current []string) []string {
	isSelf := func(w string) bool { return worldName(w) == Self }
	var out []string
	for _, w := range snapWorld {
		if isSelf(w) {
			continue
		}
		if i := strings.Index(w, "><"); i > 0 {
			w = w[:i]
		}
		out = append(out, w)
	}
	for _, w := range current {
		if isSelf(w) {
			out = append(out, w)
		}
	}
	return out
}

// worldName is the package name of a world entry (name, name=1.0, name>=1, name><Q1…, name@tag).
func worldName(w string) string {
	if i := strings.IndexAny(w, "=<>~@"); i > 0 {
		return w[:i]
	}
	return w
}

// broken lists the packages apk fix would reinstall: those whose scripts failed, flagged in the installed database.
func (s *Store) broken(ctx context.Context, fix string) []string {
	out, _ := s.c.Run(ctx, fix+" --simulate")
	var names []string
	for _, line := range strings.Split(out, "\n") {
		// (1/1) Reinstalling tripletap (1.1.1-r1)
		if i := strings.Index(line, "Reinstalling "); i >= 0 {
			if f := strings.Fields(line[i+len("Reinstalling "):]); len(f) > 0 {
				names = append(names, f[0])
			}
		}
	}
	return names
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func writeFile(path string, data []byte) error {
	if err := os.WriteFile(path+".restore", data, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".restore", path)
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.Join(lines, " ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "\n"); i >= 0 {
		s = s[i+1:]
	}
	return s
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func copyPath(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
