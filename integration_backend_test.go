//go:build integration

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The on-device backend end to end: the real cross-compiled backend/entry runs inside the fake tablet, started by appload-mock the way
// AppLoad starts it, and the test plays the QML frontend over AppLoad messages. The backend runs its commands on the tablet directly (internal/remote Local), as on a real one.

var portBinaries struct {
	once sync.Once
	dir  string
	err  error
}

// buildPortBinaries cross-compiles backend/entry (-tags server,remarkable, no cgo) and appload-mock for the fake tablet's Linux.
func buildPortBinaries(t *testing.T) string {
	t.Helper()
	portBinaries.once.Do(func() {
		dir, err := os.MkdirTemp("", "vemanager-port-binaries")
		if err != nil {
			portBinaries.err = err
			return
		}
		portBinaries.dir = dir
		env := append(os.Environ(), "GOOS=linux", "GOARCH="+runtime.GOARCH, "CGO_ENABLED=0")
		for _, build := range [][]string{
			{"build", "-tags", "server,remarkable", "-o", filepath.Join(dir, "entry"), "."},
			{"build", "-o", filepath.Join(dir, "appload-mock"), "./internal/appload/cmd/appload-mock"},
		} {
			cmd := exec.Command("go", build...)
			cmd.Env = env
			if out, err := cmd.CombinedOutput(); err != nil {
				portBinaries.err = fmt.Errorf("go %s: %v: %s", strings.Join(build, " "), err, out)
				return
			}
		}
	})
	if portBinaries.err != nil {
		t.Fatal(portBinaries.err)
	}
	return portBinaries.dir
}

// The protocol constants of appload_bridge_remarkable.go, which this test (built for the host, without the remarkable tag) cannot import.
const (
	portMsgCall    int32 = 1
	portMsgResult  int32 = 2
	portMsgEvent   int32 = 3
	portEventHello       = "backend:hello"
)

type backendMessage struct {
	Type     int32  `json:"type"`
	Contents string `json:"contents"`
}

// fakeFrontend plays the QML frontend against a backend running in the fake tablet.
type fakeFrontend struct {
	t        *testing.T
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	messages chan backendMessage
	nextID   atomic.Int64
	stderr   *lockedBuffer
	mu       sync.Mutex
	seen     []backendMessage
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func installPortBinaries(t *testing.T, tablet *fakeTablet) {
	t.Helper()
	dir := buildPortBinaries(t)
	for _, name := range []string{"entry", "appload-mock"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tablet.dir, name), data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func startBackend(t *testing.T, tablet *fakeTablet) *fakeFrontend {
	t.Helper()
	return startBackendWith(t, tablet, "exec /fake/appload-mock /fake/entry")
}

// startBackendWith runs script in the tablet to start appload-mock, which starts the relay as AppLoad would.
func startBackendWith(t *testing.T, tablet *fakeTablet, script string) *fakeFrontend {
	t.Helper()
	installPortBinaries(t, tablet)
	// AppLoad runs inside xochitl as root, so the backend gets root's home and AppLoad's working directory, the app's own.
	cmd := exec.Command("docker", "exec", "-i", "-w", "/fake", "-e", "HOME=/home/root", tablet.container, "bash", "-c", script)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeFrontend{t: t, cmd: cmd, stdin: stdin, messages: make(chan backendMessage, 1024), stderr: &lockedBuffer{}}
	cmd.Stderr = f.stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 1<<20), 64<<20)
		for scanner.Scan() {
			var m backendMessage
			if json.Unmarshal(scanner.Bytes(), &m) == nil {
				f.messages <- m
			}
		}
		close(f.messages)
	}()
	t.Cleanup(func() {
		stdin.Close()
		done := make(chan struct{})
		go func() { cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(15 * time.Second):
			cmd.Process.Kill()
		}
		if t.Failed() {
			t.Logf("backend stderr:\n%s", f.stderr.String())
		}
	})
	return f
}

func (f *fakeFrontend) send(msgType int32, contents string) {
	f.t.Helper()
	data, _ := json.Marshal(backendMessage{Type: msgType, Contents: contents})
	if _, err := f.stdin.Write(append(data, '\n')); err != nil {
		f.t.Fatal(err)
	}
}

// next returns the first message, already seen or arriving within timeout, that matches.
func (f *fakeFrontend) next(timeout time.Duration, what string, match func(backendMessage) bool) backendMessage {
	f.t.Helper()
	f.mu.Lock()
	for i, m := range f.seen {
		if match(m) {
			f.seen = append(f.seen[:i:i], f.seen[i+1:]...)
			f.mu.Unlock()
			return m
		}
	}
	f.mu.Unlock()
	deadline := time.After(timeout)
	for {
		select {
		case m, ok := <-f.messages:
			if !ok {
				f.t.Fatalf("the backend exited while waiting for %s; stderr:\n%s", what, f.stderr.String())
			}
			if match(m) {
				return m
			}
			f.mu.Lock()
			f.seen = append(f.seen, m)
			f.mu.Unlock()
		case <-deadline:
			f.t.Fatalf("no %s within %v", what, timeout)
		}
	}
}

func (f *fakeFrontend) event(timeout time.Duration, name string, match func(data json.RawMessage) bool) json.RawMessage {
	f.t.Helper()
	var data json.RawMessage
	f.next(timeout, "event "+name, func(m backendMessage) bool {
		var e struct {
			Name string          `json:"name"`
			Data json.RawMessage `json:"data"`
		}
		if m.Type != portMsgEvent || json.Unmarshal([]byte(m.Contents), &e) != nil || e.Name != name {
			return false
		}
		if match != nil && !match(e.Data) {
			return false
		}
		data = e.Data
		return true
	})
	return data
}

// call makes one binding call and returns its result, failing the test on an error result.
func (f *fakeFrontend) call(timeout time.Duration, method string, args ...any) json.RawMessage {
	f.t.Helper()
	result, callErr := f.tryCall(timeout, method, args...)
	if callErr != nil {
		f.t.Fatalf("%s: %s", method, callErr)
	}
	return result
}

func (f *fakeFrontend) tryCall(timeout time.Duration, method string, args ...any) (json.RawMessage, json.RawMessage) {
	f.t.Helper()
	id := f.nextID.Add(1)
	if args == nil {
		args = []any{}
	}
	data, _ := json.Marshal(map[string]any{"id": id, "method": method, "args": args})
	f.send(portMsgCall, string(data))
	var res struct {
		ID     int64           `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	f.next(timeout, "result of "+method, func(m backendMessage) bool {
		return m.Type == portMsgResult && json.Unmarshal([]byte(m.Contents), &res) == nil && res.ID == id
	})
	return res.Result, res.Error
}

func opDoneFor(id string) func(json.RawMessage) bool {
	return func(data json.RawMessage) bool {
		var d struct{ ID string }
		return json.Unmarshal(data, &d) == nil && d.ID == id
	}
}

func TestPortBackendEndToEnd(t *testing.T) {
	requireDocker(t)
	tablet := startFakeTablet(t, fakeTabletOptions{})
	f := startBackend(t, tablet)

	f.send(-2, "1")
	hello := f.event(30*time.Second, portEventHello, nil)
	if !strings.Contains(string(hello), `"frontends":1`) {
		t.Errorf("hello %s", hello)
	}

	// The backend connects to its own tablet at start; the same events as a desktop connect follow.
	f.event(time.Minute, "vellum:ready", nil)
	conn := f.call(10*time.Second, "ConnectionService.GetCurrentConnection")
	if !strings.Contains(string(conn), `"deviceType":"rmpp"`) {
		t.Errorf("current connection %s, want the Paper Pro", conn)
	}

	info := f.call(10*time.Second, "DeviceService.GetDeviceInfo")
	if !strings.Contains(string(info), "Paper Pro") && !strings.Contains(string(info), "Ferrari") {
		t.Errorf("device info %s, want the fake Paper Pro", info)
	}
	if arch := f.call(10*time.Second, "DeviceService.GetDeviceArchitecture", paperPro); string(arch) != `"aarch64"` {
		t.Errorf("architecture %s", arch)
	}
	installed := f.call(30*time.Second, "PackagesService.GetInstalledPackagesWithVersions")
	if !strings.Contains(string(installed), "qt-resource-rebuilder") {
		t.Errorf("installed %s, want the fake tablet's qt-resource-rebuilder", installed)
	}
	if status := f.call(10*time.Second, "DeviceService.GetXochitlStatus"); !strings.Contains(string(status), `"running":true`) {
		t.Errorf("xochitl status %s", status)
	}

	// An operation: the call returns at once, and its progress and end arrive as events.
	before := xochitlPID(tablet)
	if res := f.call(10*time.Second, "ConfigService.RestartXochitl", "op-restart"); string(res) != "null" {
		t.Errorf("RestartXochitl returned %s", res)
	}
	done := f.event(time.Minute, "op:done", opDoneFor("op-restart"))
	if !strings.Contains(string(done), `"ok":true`) {
		t.Errorf("op:done %s", done)
	}
	if after := xochitlPID(tablet); after == "" || after == before {
		t.Errorf("xochitl pid %q -> %q; the restart did not happen on the tablet", before, after)
	}

	// Outside v1, refused.
	if _, callErr := f.tryCall(10*time.Second, "ShellService.StartShell"); !strings.Contains(string(callErr), "ReferenceError") {
		t.Errorf("ShellService.StartShell error %s, want a ReferenceError", callErr)
	}
	f.event(5*time.Second, "op:output", opDoneFor("op-restart")) // its output was streamed too
}

// Closing stdin makes appload-mock send AppLoad's terminate; the backend must exit promptly and cleanly.
func TestPortBackendExitsOnTerminate(t *testing.T) {
	requireDocker(t)
	tablet := startFakeTablet(t, fakeTabletOptions{})
	f := startBackend(t, tablet)
	f.send(-2, "1")
	f.event(30*time.Second, portEventHello, nil)
	f.stdin.Close()
	done := make(chan error, 1)
	go func() { done <- f.cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("appload-mock: %v\n%s", err, f.stderr.String())
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the backend did not exit after terminate")
	}
}

// startBackendInXochitl starts appload-mock (and through it the relay) inside xochitl.service's cgroup, as AppLoad runs inside xochitl,
// so a xochitl restart kills them as systemd would. It needs the fake tablet's cgroup support (scripts/fake-remarkable/systemctl).
func startBackendInXochitl(t *testing.T, tablet *fakeTablet) *fakeFrontend {
	t.Helper()
	return startBackendWith(t, tablet, "echo $$ > /sys/fs/cgroup/xochitl.service/cgroup.procs && exec /fake/appload-mock /fake/entry")
}

func daemonPID(tablet *fakeTablet) string {
	return strings.TrimSpace(tablet.run(`pgrep -f '^/fake/entry --daemon$' || true`))
}

func waitUntil(t *testing.T, timeout time.Duration, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not happen within %v", what, timeout)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// M3: the backend outlives xochitl. An operation that restarts xochitl, and an install that a xochitl restart interrupts, both kill the
// AppLoad session (appload-mock and the relay, in xochitl's cgroup); the daemon left that cgroup, finishes, and the next session gets
// the results.
func TestPortBackendSurvivesXochitlRestart(t *testing.T) {
	requireDocker(t)
	tablet := startFakeTablet(t, fakeTabletOptions{stepSeconds: 2})
	if procs := strings.TrimSpace(tablet.run("cat /sys/fs/cgroup/xochitl.service/cgroup.procs 2>/dev/null || true")); procs == "" {
		t.Fatal("the fake tablet runs xochitl outside a xochitl.service cgroup")
	}

	f := startBackendInXochitl(t, tablet)
	f.send(-2, "1")
	f.event(30*time.Second, portEventHello, nil)
	f.event(time.Minute, "vellum:ready", nil)
	daemon := daemonPID(tablet)
	if daemon == "" {
		t.Fatal("no backend daemon is running")
	}
	if cg := strings.TrimSpace(tablet.run("cat /proc/" + daemon + "/cgroup")); cg != "0::/" {
		t.Fatalf("the daemon is in cgroup %q, want the root", cg)
	}

	// An operation that itself restarts xochitl: the session dies before op:done can reach it.
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("tablet state:\n%s", tablet.run("ps -o pid,ppid,pgid,args; echo cgroup: $(cat /sys/fs/cgroup/xochitl.service/cgroup.procs); tail -20 /var/log/fake-systemd.log; tail -20 /run/vemanager/backend.log"))
		}
	})
	f.call(10*time.Second, "ConfigService.RestartXochitl", "op-restart")
	waitUntil(t, 30*time.Second, "the AppLoad session dying with xochitl", func() bool {
		select {
		case _, ok := <-f.messages:
			return !ok
		default:
			return false
		}
	})
	if daemonPID(tablet) != daemon {
		t.Fatalf("the daemon did not survive the xochitl restart (was %s, now %q)", daemon, daemonPID(tablet))
	}

	// The next session reaches the same daemon and finds the result.
	f2 := startBackendInXochitl(t, tablet)
	f2.send(-2, "1")
	f2.event(30*time.Second, portEventHello, nil)
	var last struct {
		ID     string          `json:"id"`
		Method string          `json:"method"`
		Result json.RawMessage `json:"result"`
	}
	waitUntil(t, 30*time.Second, "the restart's result", func() bool {
		json.Unmarshal(f2.call(10*time.Second, "Backend.LastOperation"), &last)
		return last.ID == "op-restart"
	})
	if last.Method != "ConfigService.RestartXochitl" || !strings.Contains(string(last.Result), `"ok":true`) {
		t.Errorf("last operation %+v %s", last, last.Result)
	}
	if daemonPID(tablet) != daemon {
		t.Errorf("a second daemon replaced the first")
	}

	// An install, with this session dropped mid-way by a xochitl restart, as "Close, keep installing" followed by the restart would.
	f2.call(10*time.Second, "SystemService.UpdateSettings", map[string]any{"proxyMode": false})
	mods := []string{"m3-one", "m3-two", "m3-three"}
	f2.call(10*time.Second, "PackagesService.InstallPackages", "op-install", mods, mods, paperPro)
	f2.event(time.Minute, "op:progress", func(data json.RawMessage) bool {
		return strings.Contains(string(data), `"op-install"`) && strings.Contains(string(data), `"m3-one"`)
	})
	tablet.run("systemctl restart xochitl")
	waitUntil(t, 30*time.Second, "the second session dying with xochitl", func() bool {
		select {
		case _, ok := <-f2.messages:
			return !ok
		default:
			return false
		}
	})

	f3 := startBackendInXochitl(t, tablet)
	f3.send(-2, "1")
	f3.event(30*time.Second, portEventHello, nil)
	var status struct {
		Operations []struct {
			ID     string `json:"id"`
			Method string `json:"method"`
			Output string `json:"output"`
		} `json:"operations"`
	}
	json.Unmarshal(f3.call(10*time.Second, "Backend.Status"), &status)
	if len(status.Operations) == 1 {
		if op := status.Operations[0]; op.ID != "op-install" || op.Method != "PackagesService.InstallPackages" {
			t.Errorf("running operation %+v", op)
		}
		f3.event(time.Minute, "op:done", opDoneFor("op-install"))
	}
	waitUntil(t, time.Minute, "the install's result", func() bool {
		json.Unmarshal(f3.call(10*time.Second, "Backend.LastOperation"), &last)
		return last.ID == "op-install"
	})
	if !strings.Contains(string(last.Result), `"ok":true`) {
		t.Errorf("install result %s", last.Result)
	}
	installed := f3.call(30*time.Second, "PackagesService.GetInstalledPackagesWithVersions")
	for _, mod := range mods {
		if !strings.Contains(string(installed), mod) {
			t.Errorf("%s is not installed after the install finished in the background: %s", mod, installed)
		}
	}
	if saved := tablet.run("cat /home/root/.config/veManager/appload-last-operation.json"); !strings.Contains(saved, `"op-install"`) {
		t.Errorf("the last operation is not on disk: %s", saved)
	}

	// Closing the frontend with nothing running stops the daemon.
	f3.stdin.Close()
	waitUntil(t, 20*time.Second, "the daemon exiting after the frontend closed", func() bool { return daemonPID(tablet) == "" })
}

// "Close, keep installing": the frontend closes (terminate) while an operation runs; the daemon stays until it ends, then idles out.
func TestPortBackendStaysForARunningOperation(t *testing.T) {
	requireDocker(t)
	tablet := startFakeTablet(t, fakeTabletOptions{stepSeconds: 2})
	f := startBackendWith(t, tablet, "export VEMANAGER_IDLE_EXIT=3s; exec /fake/appload-mock /fake/entry")
	f.send(-2, "1")
	f.event(30*time.Second, portEventHello, nil)
	f.event(time.Minute, "vellum:ready", nil)
	f.call(10*time.Second, "SystemService.UpdateSettings", map[string]any{"proxyMode": false})
	mods := []string{"keep-one", "keep-two", "keep-three"}
	f.call(10*time.Second, "PackagesService.InstallPackages", "op-keep", mods, mods, paperPro)
	f.event(time.Minute, "op:progress", func(data json.RawMessage) bool { return strings.Contains(string(data), `"op-keep"`) })
	daemon := daemonPID(tablet)
	f.stdin.Close() // appload-mock sends terminate
	time.Sleep(time.Second)
	if daemonPID(tablet) != daemon {
		t.Fatal("the daemon exited on terminate while an install ran")
	}
	waitUntil(t, time.Minute, "the installs landing", func() bool {
		return strings.Contains(tablet.run("cat /home/root/.vellum/state/fake-installed 2>/dev/null || true"), "keep-three")
	})
	waitUntil(t, 30*time.Second, "the daemon idling out after the install", func() bool { return daemonPID(tablet) == "" })
}

// A plan applied by the backend finishes with nobody watching: the session dies right after ApplyPlan, the install's hashtable prompts
// get their default answers (build it, start with mods), and the next session finds the plan's result. Real Vellum and catalog.
func TestPortBackendAppliesAPlanUnattended(t *testing.T) {
	requireDocker(t)
	tablet, app := vellumTablet(t)
	mod := modsHashtableMod(t, app)

	f := startBackendInXochitl(t, tablet)
	f.send(-2, "1")
	f.event(30*time.Second, portEventHello, nil)
	f.event(time.Minute, "vellum:ready", nil)
	var planID string
	json.Unmarshal(f.call(10*time.Second, "Backend.ApplyPlan", map[string]any{
		"device": paperPro, "remove": []string{}, "upgrade": []string{}, "install": []string{mod}, "installFirst": false,
	}), &planID)
	if planID == "" {
		t.Fatal("ApplyPlan returned no plan id")
	}
	f.event(30*time.Second, "plan:phase", nil)
	tablet.run("systemctl restart xochitl")

	// Nobody opens the app while the plan runs: an attached frontend would be the one to answer its prompts.
	waitUntil(t, 4*time.Minute, "the plan finishing with nobody watching", func() bool {
		return strings.Contains(tablet.run("cat /run/vemanager/backend.log"), "plan "+planID+" ")
	})

	f2 := startBackendInXochitl(t, tablet)
	f2.send(-2, "1")
	f2.event(30*time.Second, portEventHello, nil)
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("status: %s", f2.call(10*time.Second, "Backend.Status"))
			t.Logf("daemon log:\n%s", tablet.run("tail -40 /run/vemanager/backend.log"))
		}
	})
	var last struct {
		PlanID  string   `json:"planId"`
		Outcome string   `json:"outcome"`
		Error   string   `json:"error"`
		Done    []string `json:"done"`
	}
	json.Unmarshal(f2.call(10*time.Second, "Backend.LastPlan"), &last)
	if last.PlanID != planID {
		t.Fatalf("LastPlan is %+v, want %s", last, planID)
	}
	if last.Outcome != "succeeded" || len(last.Done) != 1 || last.Done[0] != "install" {
		t.Fatalf("plan %+v", last)
	}
	var op struct {
		AutoAnswered *struct{ Title, Answer string } `json:"autoAnswered"`
	}
	json.Unmarshal(f2.call(10*time.Second, "Backend.LastOperation"), &op)
	if op.AutoAnswered == nil || op.AutoAnswered.Title != "Hashtable rebuilt" || op.AutoAnswered.Answer != "start_with_mods" {
		t.Errorf("the install's last prompt was not answered with Start with mods: %+v", op.AutoAnswered)
	}
	if installed := f2.call(30*time.Second, "PackagesService.GetInstalledPackagesWithVersions"); !strings.Contains(string(installed), `"`+mod+`"`) {
		t.Errorf("%s not installed: %s", mod, installed)
	}
}
