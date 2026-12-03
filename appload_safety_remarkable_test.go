//go:build remarkable

package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestAutoLimitSizesStorageFromTheMods(t *testing.T) {
	const mb = 1 << 20
	cases := []struct {
		needed, free, want int64
	}{
		{179 * mb, 45000 * mb, 537 * mb}, // the Paper Pro this was tried on: three times its mods
		{50 * mb, 45000 * mb, 500 * mb},  // few mods: the default
		{179 * mb, 3000 * mb, 300 * mb},  // little free space: a tenth of it
		{179 * mb, 0, 537 * mb},          // free space unknown: no cap
	}
	for _, c := range cases {
		if got := autoLimit(c.needed, c.free); got != c.want {
			t.Errorf("autoLimit(%d MB, %d MB free) = %d MB, want %d MB", c.needed/mb, c.free/mb, got/mb, c.want/mb)
		}
	}
}

// fakeLauncherctl answers the safety check's commands as a tablet with launcherctl would: apps is the current launcher's app list,
// running reports whether the xovi app runs (called each time, so a test can crash it), xochitlActive is xochitl.service's state.
type fakeLauncherctl struct {
	none          bool // no launcherctl
	apps          string
	running       func() bool
	xochitlActive bool
	calls         []string
}

func (f *fakeLauncherctl) run(_ context.Context, script string) (string, error) {
	f.calls = append(f.calls, script)
	switch {
	case strings.Contains(script, "list-apps") && strings.Contains(script, "exit 3"):
		if f.none {
			return "", errors.New("exit status 3")
		}
		return f.apps, nil
	case strings.HasPrefix(script, "systemctl show xochitl"):
		state := "inactive"
		if f.xochitlActive {
			state = "active"
		}
		return "NRestarts=0\nActiveState=" + state + "\n", nil
	case strings.HasSuffix(script, "list-running-apps 2>/dev/null"):
		if f.running != nil && f.running() {
			return "xovi\n", nil
		}
		return "", nil
	}
	return "", nil
}

func (f *fakeLauncherctl) count(part string) int {
	n := 0
	for _, c := range f.calls {
		if strings.Contains(c, part) {
			n++
		}
	}
	return n
}

// The check picks how to watch from what launcherctl reports, with no launcher names: a launcher listing the xovi app (oxide with
// oxide-xovi, or any other) is watched through launcherctl; one that is xochitl itself through xochitl's restarts.
func TestRollbackWatchModeFollowsLauncherctl(t *testing.T) {
	cases := []struct {
		name string
		f    fakeLauncherctl
		want watchMode
	}{
		{"no launcherctl", fakeLauncherctl{none: true}, watchXochitl},
		{"appload launcher", fakeLauncherctl{apps: "vemanager\nkoreader\n", xochitlActive: true}, watchXochitl},
		{"stock (none) launcher", fakeLauncherctl{apps: "xochitl\n", xochitlActive: true}, watchXochitl},
		{"oxide with oxide-xovi", fakeLauncherctl{apps: "codes.eeems.fret\nxovi\n"}, watchXoviApp},
		{"some future launcher with a xovi app", fakeLauncherctl{apps: "xovi\n", xochitlActive: false}, watchXoviApp},
		{"a launcher that runs no mods", fakeLauncherctl{apps: "codes.eeems.fret\n"}, watchNone},
	}
	for _, c := range cases {
		s := &safety{run: c.f.run}
		if got := s.watchMode(context.Background()); got != c.want {
			t.Errorf("%s: watchMode = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRollbackWatchesTheXoviAppThroughLauncherctl(t *testing.T) {
	t.Setenv("VEMANAGER_HEALTH_WINDOW", "300ms")
	defer func(d time.Duration) { xoviAppPoll = d }(xoviAppPoll)
	xoviAppPoll = 20 * time.Millisecond

	// Healthy: restarted through launcherctl so the changes load, then it keeps running.
	f := &fakeLauncherctl{apps: "xovi\n", running: func() bool { return true }}
	s := &safety{run: f.run}
	if reason := s.broken(context.Background(), watchXoviApp, 0); reason != "" {
		t.Fatalf("healthy app reported broken: %s", reason)
	}
	if f.count("stop-app xovi") != 1 || f.count("start-app xovi") == 0 {
		t.Errorf("the xovi app was not restarted through launcherctl: %q", f.calls)
	}
	if f.count("/home/root/xovi/start") != 1 { // only as the branch for tablets without launcherctl, inside the one restart script
		t.Errorf("calls %q", f.calls)
	}

	// Crashing: it stops, is started once more, and stops again: broken.
	polls := 0
	f = &fakeLauncherctl{apps: "xovi\n", running: func() bool { polls++; return polls%3 != 0 }}
	s = &safety{run: f.run}
	if reason := s.broken(context.Background(), watchXoviApp, 0); !strings.Contains(reason, "stopped 2 times") {
		t.Errorf("crashing app: %q", reason)
	}

	// Never comes back after a crash.
	polls = 0
	f = &fakeLauncherctl{apps: "xovi\n", running: func() bool { polls++; return polls == 1 }}
	s = &safety{run: f.run}
	if reason := s.broken(context.Background(), watchXoviApp, 0); !strings.Contains(reason, "did not start") {
		t.Errorf("app that does not start again: %q", reason)
	}
}
