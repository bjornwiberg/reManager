//go:build remarkable

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/unix"

	"reManager/internal/executor"
	"reManager/internal/httputil"
	"reManager/internal/snapshot"
	"reManager/internal/vellum"
)

// Safety: a known good set to go back to (docs/port/M7-snapshots.md). Before every apply the daemon takes a snapshot of the installed
// mods. After it, it watches the interface: xochitl restarts itself when it crashes or hangs (its watchdog), and the 4th start in 10
// minutes sends the tablet to emergency mode, so two automatic restarts within the watch window mean the changes broke it. The daemon
// then clears the failure count, starts the interface without mods, restores the snapshot and starts it with mods again. A healthy
// result becomes the known good snapshot.
//
//	plan:safety  {planId, …planDoneEvent with safety}   the check's progress and result, after plan:done
//	snapshot:progress {job, step}                       a snapshot being taken or restored by hand
//	snapshot:done {job, kind, ok, error, notes, id}

const (
	eventPlanSafety       = "plan:safety"
	eventSnapshotProgress = "snapshot:progress"
	eventSnapshotDone     = "snapshot:done"
)

// planSafety is a plan's snapshot and the interface check after it.
type planSafety struct {
	Snapshot string `json:"snapshot,omitempty"` // the snapshot taken before the plan
	// Health: checking, healthy, rolling-back, rolled-back, rollback-failed, interrupted (the daemon stopped during the check), off
	// (automatic rollback is turned off), none (no snapshot could be taken).
	Health  string   `json:"health"`
	Message string   `json:"message,omitempty"`
	Notes   []string `json:"notes,omitempty"`
}

type safetySettings struct {
	AutoRollback bool `json:"autoRollback"`
}

func loadSafetySettings(path string) safetySettings {
	settings := safetySettings{AutoRollback: true}
	if data, err := os.ReadFile(path); err == nil {
		json.Unmarshal(data, &settings)
	}
	return settings
}

type safety struct {
	b            *appLoadBridge
	dir          string
	settingsPath string
	run          snapshot.Runner

	mu  sync.Mutex
	job string // a snapshot taken or restored by hand
}

func newSafety(b *appLoadBridge, stateDir string) *safety {
	return &safety{b: b, dir: stateDir, settingsPath: filepath.Join(stateDir, "safety.json"), run: shellRunner}
}

// snapshotStore is the snapshots in stateDir. Their storage is sized automatically (autoLimit), so there is nothing to set.
func snapshotStore(stateDir string) *snapshot.Store {
	c := snapshot.Tablet(filepath.Join(stateDir, "snapshots"), shellRunner, download)
	c.MaxTotal = autoLimit(snapshot.New(c).Usage().Needed, freeSpace(stateDir))
	return snapshot.New(c)
}

// autoLimit sizes the snapshots' storage from the installed mods: room for three times their size (the current set and earlier
// versions after changes), at least the default, but never more than a tenth of the free space.
func autoLimit(needed, free int64) int64 {
	limit := 3 * needed
	if limit < snapshot.DefaultLimit {
		limit = snapshot.DefaultLimit
	}
	if free > 0 && limit > free/10 {
		limit = free / 10
	}
	return limit
}

func freeSpace(dir string) int64 {
	var fs unix.Statfs_t
	if unix.Statfs(dir, &fs) != nil {
		return 0
	}
	return int64(fs.Bavail) * int64(fs.Bsize)
}

func (s *safety) store() *snapshot.Store { return snapshotStore(s.dir) }

// shellRunner runs a script on this tablet (the daemon runs on it, as root).
func shellRunner(ctx context.Context, script string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "sh", "-c", script).CombinedOutput()
	return string(out), err
}

func download(ctx context.Context, url, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := httputil.NewClient(5 * time.Minute).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (s *safety) settings() safetySettings { return loadSafetySettings(s.settingsPath) }

func (s *safety) saveSettings(settings safetySettings) error {
	data, _ := json.Marshal(settings)
	return os.WriteFile(s.settingsPath, data, 0o600)
}

func (s *safety) setAutoRollback(on bool) error {
	settings := s.settings()
	settings.AutoRollback = on
	return s.saveSettings(settings)
}

// safetyStatus is the settings with what the System view says about the snapshots' storage: how much they use, the automatic limit,
// how much saving every mod would take, and the space free on /home.
type safetyStatus struct {
	safetySettings
	UsedMB  int `json:"usedMB"`
	LimitMB int `json:"limitMB"`
	// NeededMB is the installed size of the mods: saving each once takes at most this, as package files are compressed.
	NeededMB int `json:"neededMB"`
	Mods     int `json:"mods"`
	FreeMB   int `json:"freeMB"`
	// Launcher is launcherctl's current launcher ("" without launcherctl); Watchable is whether automatic rollback can watch it (false
	// only for a launcher that runs no mods).
	Launcher  string `json:"launcher"`
	Watchable bool   `json:"watchable"`
}

func (s *safety) status() safetyStatus {
	mb := func(n int64) int { return int((n + 1<<19) >> 20) }
	u := s.store().Usage()
	launcher := s.launcher(s.b.ctx)
	return safetyStatus{safetySettings: s.settings(), UsedMB: mb(u.Used), LimitMB: mb(u.Limit), NeededMB: mb(u.Needed), Mods: u.Mods, FreeMB: mb(freeSpace(s.dir)),
		Launcher: launcher, Watchable: s.watchMode(s.b.ctx) != watchNone}
}

// xochitlState is what systemd says about the interface.
type xochitlState struct {
	restarts int
	active   bool
	known    bool
}

func (s *safety) xochitl(ctx context.Context) xochitlState {
	out, err := s.run(ctx, "systemctl show xochitl -p NRestarts -p ActiveState")
	if err != nil {
		return xochitlState{}
	}
	var st xochitlState
	for _, line := range strings.Split(out, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch key {
		case "NRestarts":
			st.restarts, _ = strconv.Atoi(value)
			st.known = true
		case "ActiveState":
			st.active = value == "active"
		}
	}
	return st
}

// launcher is launcherctl's current launcher, or "" without launcherctl.
func (s *safety) launcher(ctx context.Context) string {
	out, _ := s.run(ctx, fmt.Sprintf("[ -x %[1]s ] && %[1]s current-launcher 2>/dev/null", snapshot.Launcherctl))
	return vellum.ParseLauncherName(out)
}

// watchMode is how the check after an apply tells whether the interface with mods is healthy.
type watchMode string

const (
	// watchXochitl counts xochitl.service's restarts: without launcherctl, or with a launcher that is xochitl itself (appload, none).
	watchXochitl watchMode = "xochitl"
	// watchXoviApp asks launcherctl whether the xovi app is running: a launcher that replaces xochitl and runs it with mods as an app
	// (oxide, with oxide-xovi), or any other launcher that lists one.
	watchXoviApp watchMode = "xovi-app"
	// watchNone: the launcher neither is xochitl nor runs the xovi app, so no mods load under it and there is nothing to watch.
	watchNone watchMode = ""
)

// watchModeFor decides from what launcherctl reports, not from launcher names: a launcher listing the xovi app runs mods through it;
// otherwise mods run in xochitl.service, if that is the interface at all.
func (s *safety) watchMode(ctx context.Context) watchMode {
	out, err := s.run(ctx, fmt.Sprintf("[ -x %[1]s ] || exit 3; %[1]s list-apps 2>/dev/null; true", snapshot.Launcherctl))
	if err != nil {
		return watchXochitl // no launcherctl
	}
	if hasLine(out, executor.XoviApp) {
		return watchXoviApp
	}
	if st := s.xochitl(ctx); st.known && st.active {
		return watchXochitl
	}
	return watchNone
}

func hasLine(out, want string) bool {
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

// xoviAppRunning reports whether the launcher lists the xovi app as running.
func (s *safety) xoviAppRunning(ctx context.Context) bool {
	out, _ := s.run(ctx, snapshot.Launcherctl+" list-running-apps 2>/dev/null")
	return hasLine(out, executor.XoviApp)
}

// healthWindow is how long the interface is watched after an apply: twice its 60 s watchdog and some.
func healthWindow() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("VEMANAGER_HEALTH_WINDOW")); err == nil && d > 0 {
		return d
	}
	return 3 * time.Minute
}

// broken watches the interface for the window and reports why it is broken, or "" when it stayed up.
func (s *safety) broken(ctx context.Context, mode watchMode, baseline int) string {
	if mode == watchXoviApp {
		return s.xoviAppBroken(ctx)
	}
	return s.xochitlBroken(ctx, baseline)
}

// xochitlBroken counts xochitl.service's restarts. baseline is NRestarts from before the changes: systemd counts only its own restarts
// (crashes, watchdog), not the starts the changes asked for.
func (s *safety) xochitlBroken(ctx context.Context, baseline int) string {
	deadline := time.Now().Add(healthWindow())
	for {
		st := s.xochitl(ctx)
		if st.known && st.restarts-baseline >= 2 {
			return fmt.Sprintf("The interface crashed %d times after the changes.", st.restarts-baseline)
		}
		if time.Now().After(deadline) {
			if st.known && !st.active {
				return "The interface was not running after the changes."
			}
			return ""
		}
		select {
		case <-ctx.Done():
			return ""
		case <-time.After(time.Second):
		}
	}
}

// xoviAppPoll is how often the xovi app is looked for; launcherctl asks the launcher each time, so less often than systemd.
var xoviAppPoll = 2 * time.Second

// xoviAppBroken restarts the xovi app through launcherctl, so the changes load, and watches it: a launcher such as oxide does not
// restart an app that crashed, so the check starts it again once, and a second stop means the changes broke it.
func (s *safety) xoviAppBroken(ctx context.Context) string {
	s.run(ctx, executor.WithXochitlStartReset(executor.RestartXochitlKeepingMods))
	deadline := time.Now().Add(healthWindow())
	stops := 0
	for {
		if !s.xoviAppRunning(ctx) {
			stops++
			if stops >= 2 {
				return fmt.Sprintf("The interface (the %s app) stopped %d times after the changes.", executor.XoviApp, stops)
			}
			s.run(ctx, executor.StartXoviApp)
			if !s.xoviAppRunning(ctx) {
				return fmt.Sprintf("The interface (the %s app) did not start after the changes.", executor.XoviApp)
			}
		}
		if time.Now().After(deadline) {
			return ""
		}
		select {
		case <-ctx.Done():
			return ""
		case <-time.After(xoviAppPoll):
		}
	}
}

// before takes the pre-apply snapshot and notes the interface's restart count. It never stops the plan: without a snapshot the plan
// runs as before, and its result says there was none.
func (s *safety) before(planID string) (*planSafety, watchMode, int) {
	st := s.xochitl(s.b.ctx)
	mode := s.watchMode(s.b.ctx)
	s.b.DispatchWailsEvent(&application.CustomEvent{Name: eventSnapshotProgress, Data: map[string]string{"job": planID, "step": "Saving your current mods"}})
	snap, err := s.store().Create(s.b.ctx, "pre-apply", func(step string) {
		s.b.DispatchWailsEvent(&application.CustomEvent{Name: eventSnapshotProgress, Data: map[string]string{"job": planID, "step": step}})
	})
	if err != nil {
		log.Printf("plan %s: no snapshot: %v", planID, err)
		return &planSafety{Health: "none", Message: "No snapshot could be taken first: " + err.Error()}, mode, st.restarts
	}
	result := &planSafety{Snapshot: snap.ID, Health: "checking"}
	if len(snap.Unsaved) > 0 {
		result.Notes = append(result.Notes, "Not saved, so a restore takes the newest from Vellum: "+strings.Join(snap.Unsaved, ", "))
	}
	if !s.settings().AutoRollback {
		result.Health = "off"
	} else if mode == watchNone {
		result.Health = "not-watched"
		result.Message = "The " + s.launcher(s.b.ctx) + " launcher runs no mods (no " + executor.XoviApp + " app), so there is nothing to watch. If something breaks, restore a snapshot in System › Safety, or over SSH."
	}
	return result, mode, st.restarts
}

// after watches the interface and rolls back if the changes broke it. update reports each step (plan:safety).
func (s *safety) after(planID string, result *planSafety, mode watchMode, baseline int, update func()) {
	ctx := s.b.ctx
	reason := s.broken(ctx, mode, baseline)
	if reason == "" {
		result.Health = "healthy"
		update()
		// The set that works becomes the known good one.
		if snap, err := s.store().Create(ctx, "known-good", nil); err == nil {
			s.store().MarkKnownGood(snap.ID)
		}
		return
	}
	log.Printf("plan %s: %s Rolling back to %s", planID, reason, result.Snapshot)
	result.Health, result.Message = "rolling-back", reason
	update()
	snap, err := s.store().Get(result.Snapshot)
	var notes []string
	if err == nil {
		notes, err = s.store().Restore(ctx, snap, true, func(step string) {
			s.b.DispatchWailsEvent(&application.CustomEvent{Name: eventSnapshotProgress, Data: map[string]string{"job": planID, "step": step}})
		})
	}
	result.Notes = append(result.Notes, notes...)
	if err == nil {
		after := s.xochitl(ctx)
		if s.broken(ctx, mode, after.restarts) == "" {
			result.Health = "rolled-back"
			result.Message = reason + " veManager put back your mods as they were before (snapshot of " + snap.Created.Local().Format("15:04") + ")."
			update()
			return
		}
		err = errors.New("the interface still did not start with your previous mods")
	}
	// Last resort: the interface without mods, so the tablet stays usable.
	s.run(ctx, snapshot.StopModsScript())
	result.Health = "rollback-failed"
	result.Message = reason + " Putting back your previous mods did not help (" + err.Error() + "), so the interface now runs without mods. Over SSH: " + snapshotCommand + " list, then restore one; or vellum del the mods you just added."
	update()
}

// startJob runs a snapshot taken or restored by hand in the background, one at a time and not during a plan.
func (s *safety) startJob(kind string, work func(ctx context.Context, progress func(string)) (string, []string, error)) (string, error) {
	if s.b.plans.running() {
		return "", errPlanRunning
	}
	s.mu.Lock()
	if s.job != "" {
		s.mu.Unlock()
		return "", errors.New("a snapshot is already being taken or restored")
	}
	id := fmt.Sprintf("snapshot-%d", time.Now().UnixNano())
	s.job = id
	s.mu.Unlock()
	log.Printf("snapshot job %s (%s) started", id, kind)
	go func() {
		snapID, notes, err := work(s.b.ctx, func(step string) {
			log.Printf("snapshot job %s: %s", id, step)
			s.b.DispatchWailsEvent(&application.CustomEvent{Name: eventSnapshotProgress, Data: map[string]string{"job": id, "step": step}})
		})
		done := snapshotJobResult{Job: id, Kind: kind, OK: err == nil, Notes: notes, ID: snapID, FinishedAt: time.Now()}
		if err != nil {
			done.Error = err.Error()
			log.Printf("snapshot job %s failed: %v", id, err)
		} else {
			log.Printf("snapshot job %s done (%s)", id, snapID)
		}
		// Kept on disk: a restore restarts the interface, which closes veManager, so the result is shown when it opens again.
		if data, err := json.Marshal(done); err == nil {
			os.WriteFile(s.lastJobPath(), data, 0o600)
		}
		s.mu.Lock()
		s.job = ""
		s.mu.Unlock()
		s.b.DispatchWailsEvent(&application.CustomEvent{Name: eventSnapshotDone, Data: done})
	}()
	return id, nil
}

// snapshotJobResult is how a snapshot taken or restored by hand ended (snapshot:done, Backend.LastSnapshotJob).
type snapshotJobResult struct {
	Job        string    `json:"job"`
	Kind       string    `json:"kind"`
	OK         bool      `json:"ok"`
	Error      string    `json:"error,omitempty"`
	Notes      []string  `json:"notes,omitempty"`
	ID         string    `json:"id,omitempty"`
	FinishedAt time.Time `json:"finishedAt"`
}

func (s *safety) lastJobPath() string { return filepath.Join(s.dir, "snapshot-last-job.json") }

func (s *safety) lastJob() *snapshotJobResult {
	data, err := os.ReadFile(s.lastJobPath())
	if err != nil {
		return nil
	}
	var r snapshotJobResult
	if json.Unmarshal(data, &r) != nil {
		return nil
	}
	return &r
}

func (s *safety) busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.job != ""
}

// snapshotSummary is a snapshot as the System view lists it.
type snapshotSummary struct {
	ID        string    `json:"id"`
	Created   time.Time `json:"created"`
	Reason    string    `json:"reason"`
	Mods      int       `json:"mods"`
	KnownGood bool      `json:"knownGood"`
	Unsaved   []string  `json:"unsaved,omitempty"`
	OtherOS   bool      `json:"otherOS,omitempty"`
	// Current is set when the installed mods match it: restoring it changes nothing.
	Current bool `json:"current,omitempty"`
}

func (s *safety) list() []snapshotSummary {
	var currentOS string
	if snaps := s.store().List(); len(snaps) > 0 {
		currentOS = snaps[0].OS
	}
	out := []snapshotSummary{}
	st := s.store()
	for _, snap := range st.List() {
		d, err := st.Diff(snap)
		out = append(out, snapshotSummary{ID: snap.ID, Created: snap.Created, Reason: snap.Reason, Mods: len(snap.Packages), KnownGood: snap.KnownGood, Unsaved: snap.Unsaved,
			OtherOS: currentOS != "" && snap.OS != currentOS, Current: err == nil && d.Empty()})
	}
	return out
}

// callSafety answers the Backend.* snapshot methods.
func (b *appLoadBridge) callSafety(method string, args []json.RawMessage) (any, error) {
	if b.safety == nil {
		return nil, errors.New("snapshots are not available")
	}
	s := b.safety
	stringArg := func() string {
		var v string
		if len(args) > 0 {
			json.Unmarshal(args[0], &v)
		}
		return v
	}
	switch method {
	case "Backend.Snapshots":
		return s.list(), nil
	case "Backend.SnapshotDiff":
		snap, err := s.store().Get(stringArg())
		if err != nil {
			return nil, err
		}
		return s.store().Diff(snap)
	case "Backend.CreateSnapshot":
		return s.startJob("create", func(ctx context.Context, progress func(string)) (string, []string, error) {
			snap, err := s.store().Create(ctx, "manual", progress)
			if err != nil {
				return "", nil, err
			}
			return snap.ID, nil, nil
		})
	case "Backend.RestoreSnapshot":
		id := stringArg()
		return s.startJob("restore", func(ctx context.Context, progress func(string)) (string, []string, error) {
			st := s.store()
			snap, err := st.Get(id)
			if err != nil {
				return "", nil, err
			}
			// The mods as they are now, so the restore itself can be undone ("Before restoring").
			st.Hold(snap.ID)
			defer func() { st.Hold(""); st.Prune() }()
			progress("Saving your current mods first, so this can be undone")
			if _, err := st.Create(ctx, "pre-restore", progress); err != nil {
				return snap.ID, nil, fmt.Errorf("could not save your current mods first: %w", err)
			}
			// The interface restarts at the end, which closes veManager: say so, and give the dialog time to show on e-ink first.
			progress("veManager closes in a moment while the interface restarts; you may need to unlock the tablet. Open veManager again to see the result")
			select {
			case <-ctx.Done():
				return snap.ID, nil, ctx.Err()
			case <-time.After(4 * time.Second):
			}
			notes, err := st.Restore(ctx, snap, false, progress)
			return snap.ID, notes, err
		})
	case "Backend.LastSnapshotJob":
		if s.busy() {
			return nil, nil
		}
		return s.lastJob(), nil
	case "Backend.ClearLastSnapshotJob":
		os.Remove(s.lastJobPath())
		return nil, nil
	case "Backend.DeleteSnapshot":
		if s.b.plans.running() || s.busy() {
			return nil, errors.New("snapshots cannot be deleted while changes are applied or checked, or a snapshot is restored")
		}
		return nil, s.store().Delete(stringArg())
	case "Backend.MarkKnownGood":
		return nil, s.store().MarkKnownGood(stringArg())
	case "Backend.SafetySettings":
		return s.status(), nil
	case "Backend.SetAutoRollback":
		var on bool
		if len(args) > 0 {
			json.Unmarshal(args[0], &on)
		}
		return nil, s.setAutoRollback(on)
	}
	return nil, fmt.Errorf("unknown method: %s", method)
}

var safetyMethods = []string{
	"Backend.Snapshots", "Backend.SnapshotDiff", "Backend.CreateSnapshot", "Backend.RestoreSnapshot", "Backend.MarkKnownGood",
	"Backend.SafetySettings", "Backend.SetAutoRollback", "Backend.LastSnapshotJob", "Backend.ClearLastSnapshotJob",
	"Backend.DeleteSnapshot",
}
