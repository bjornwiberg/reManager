//go:build integration

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The tablet going to sleep, or losing its network, while the on-device app downloads and installs (docs/port/M5-packaging.md, sleep
// and network loss). On the tablet reManager downloads packages itself (proxy mode, on by default) and hands them to Vellum, so the
// network that matters is between the backend and packages.vellum.delivery. Here it runs through flakyProxy, a CONNECT proxy in this
// test that can slow, hold, black-hole or reset the real download; and `docker pause` freezes every process on the fake tablet, as a
// suspend does.
//
// Two differences from a real suspend: the clocks keep running while the container is paused (a suspend stops the monotonic clock that
// reManager's timeouts use), so pauses here stay short of every timeout; and Wi-Fi coming back is the proxy forwarding again.

type flakyProxy struct {
	t    *testing.T
	ln   net.Listener
	mu   sync.Mutex
	cond *sync.Cond
	// mode: pass forwards; throttle forwards about 1 KB/s; hold forwards nothing until the mode changes; blackhole likewise, as a peer
	// that vanished (the test never lets it go).
	mode  string
	conns []net.Conn
}

func startFlakyProxy(t *testing.T) *flakyProxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &flakyProxy{t: t, ln: ln, mode: "pass"}
	p.cond = sync.NewCond(&p.mu)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go p.serve(c)
		}
	}()
	t.Cleanup(func() { ln.Close(); p.reset() })
	return p
}

func (p *flakyProxy) port() int { return p.ln.Addr().(*net.TCPAddr).Port }

func (p *flakyProxy) set(mode string) {
	p.mu.Lock()
	p.mode = mode
	p.mu.Unlock()
	p.cond.Broadcast()
}

// reset closes every tunnel, as a network that drops connections does, and forwards normally afterwards.
func (p *flakyProxy) reset() {
	p.mu.Lock()
	for _, c := range p.conns {
		c.Close()
	}
	p.conns = nil
	p.mode = "pass"
	p.mu.Unlock()
	p.cond.Broadcast()
}

// gate waits while the network is held and returns the mode to forward in.
func (p *flakyProxy) gate() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	for p.mode == "hold" || p.mode == "blackhole" {
		p.cond.Wait()
	}
	return p.mode
}

func (p *flakyProxy) serve(client net.Conn) {
	reader := bufio.NewReader(client)
	req, err := http.ReadRequest(reader)
	if err != nil || req.Method != http.MethodConnect {
		client.Close()
		return
	}
	upstream, err := net.DialTimeout("tcp", req.Host, 15*time.Second)
	if err != nil {
		fmt.Fprintf(client, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
		client.Close()
		return
	}
	p.mu.Lock()
	p.conns = append(p.conns, client, upstream)
	p.mu.Unlock()
	fmt.Fprintf(client, "HTTP/1.1 200 Connection established\r\n\r\n")
	pipe := func(dst net.Conn, src io.Reader) {
		defer dst.Close()
		buf := make([]byte, 32*1024)
		for {
			mode := p.gate()
			n := len(buf)
			if mode == "throttle" {
				n = 256
			}
			read, err := src.Read(buf[:n])
			if read > 0 {
				p.gate()
				if _, werr := dst.Write(buf[:read]); werr != nil {
					return
				}
				if mode == "throttle" {
					time.Sleep(250 * time.Millisecond)
				}
			}
			if err != nil {
				return
			}
		}
	}
	go pipe(upstream, reader)
	pipe(client, upstream)
}

func (f *fakeTablet) pause(on bool) {
	f.t.Helper()
	verb := "unpause"
	if on {
		verb = "pause"
	}
	if out, err := exec.Command("docker", verb, f.container).CombinedOutput(); err != nil {
		f.t.Fatalf("docker %s: %v: %s", verb, err, out)
	}
}

type sleepPlanDone struct {
	PlanID  string   `json:"planId"`
	Outcome string   `json:"outcome"`
	Phase   string   `json:"phase"`
	Error   string   `json:"error"`
	Done    []string `json:"done"`
}

func TestPortSleepAndNetworkLoss(t *testing.T) {
	requireDocker(t)
	proxy := startFlakyProxy(t)
	tablet := startFakeTablet(t, fakeTabletOptions{stepSeconds: 1, hashtabSeconds: 1})
	if out, _ := exec.Command("docker", "exec", tablet.container, "sh", "-c", fmt.Sprintf("nc -z -w 5 host.docker.internal %d && echo ok", proxy.port())).CombinedOutput(); !strings.Contains(string(out), "ok") {
		t.Skipf("the fake tablet cannot reach this test's proxy through host.docker.internal (Docker Desktop provides it): %s", out)
	}
	const stallLimit = 45 * time.Second
	f := startBackendWith(t, tablet, fmt.Sprintf("export HTTPS_PROXY=http://host.docker.internal:%d VEMANAGER_STALL_LIMIT=%v; exec /fake/appload-mock /fake/entry", proxy.port(), stallLimit))
	f.send(-2, "1")
	f.event(30*time.Second, portEventHello, nil)
	f.event(time.Minute, "vellum:ready", nil)
	// Nobody watching, as with the app closed: the backend answers any question itself.
	f.send(-3, "0")
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("daemon log:\n%s", tablet.run("tail -60 /run/vemanager/backend.log"))
		}
	})

	var catalog []PackageInfo
	deadline := time.Now().Add(time.Minute)
	for len(catalog) == 0 && time.Now().Before(deadline) {
		json.Unmarshal(f.call(30*time.Second, "PackagesService.GetPackages", paperPro, "3.26.0.68", "aarch64"), &catalog)
		if len(catalog) == 0 {
			time.Sleep(time.Second)
		}
	}
	mod := ""
	for _, want := range modsSmallModPreference {
		if i := slices.IndexFunc(catalog, func(p PackageInfo) bool { return p.Name == want && len(p.Depends) == 0 }); i >= 0 {
			mod = want
			break
		}
	}
	if mod == "" {
		t.Fatalf("none of %v is in the catalog", modsSmallModPreference)
	}
	t.Logf("installing %s", mod)

	apply := func(change string) string {
		t.Helper()
		plan := map[string]any{"device": paperPro, "remove": []string{}, "upgrade": []string{}, "install": []string{}, "installFirst": false}
		plan[change] = []string{mod}
		var id string
		json.Unmarshal(f.call(10*time.Second, "Backend.ApplyPlan", plan), &id)
		if id == "" {
			t.Fatal("ApplyPlan returned no plan id")
		}
		return id
	}
	finished := func(id string, timeout time.Duration) sleepPlanDone {
		t.Helper()
		var done sleepPlanDone
		json.Unmarshal(f.event(timeout, "plan:done", func(data json.RawMessage) bool { return strings.Contains(string(data), `"planId":"`+id+`"`) }), &done)
		return done
	}
	// downloading waits for this plan's install to start downloading the mod itself (not the package index before it).
	downloading := func(id string) {
		t.Helper()
		f.event(2*time.Minute, "op:progress", func(data json.RawMessage) bool {
			return strings.Contains(string(data), `"id":"`+id+`-install"`) && strings.Contains(string(data), "Downloading "+mod)
		})
		time.Sleep(3 * time.Second) // into the download, at the throttled rate
	}
	installThenRemove := func(what string, id string) {
		t.Helper()
		if done := finished(id, 3*time.Minute); done.Outcome != "succeeded" {
			t.Fatalf("%s: %+v", what, done)
		}
		if done := finished(apply("remove"), 2*time.Minute); done.Outcome != "succeeded" {
			t.Fatalf("removing %s again: %+v", mod, done)
		}
	}

	t.Run("a short sleep that the connection survives", func(t *testing.T) {
		proxy.set("throttle")
		id := apply("install")
		downloading(id)
		proxy.set("hold")
		tablet.pause(true)
		time.Sleep(15 * time.Second)
		tablet.pause(false)
		proxy.set("pass")
		installThenRemove("the install after the sleep", id)
	})

	t.Run("a sleep that loses the connection", func(t *testing.T) {
		proxy.set("throttle")
		id := apply("install")
		downloading(id)
		proxy.set("blackhole")
		tablet.pause(true)
		time.Sleep(10 * time.Second)
		tablet.pause(false)
		woke := time.Now()
		done := finished(id, 3*time.Minute)
		t.Logf("after %v awake: %+v", time.Since(woke).Round(time.Second), done)
		if done.Outcome != "failed" || done.Phase != "install" || done.Error == "" {
			t.Fatalf("the plan did not fail with a reason: %+v", done)
		}
		if waited := time.Since(woke); waited > 90*time.Second {
			t.Errorf("the plan took %v to give up", waited)
		}
		proxy.reset()
		installThenRemove("applying again once the network is back", apply("install"))
	})

	t.Run("the network drops the connection", func(t *testing.T) {
		proxy.set("throttle")
		id := apply("install")
		downloading(id)
		dropped := time.Now()
		proxy.reset()
		done := finished(id, 2*time.Minute)
		t.Logf("after %v: %+v", time.Since(dropped).Round(time.Second), done)
		if done.Outcome != "failed" || done.Error == "" {
			t.Fatalf("the plan did not fail with a reason: %+v", done)
		}
		if waited := time.Since(dropped); waited > 30*time.Second {
			t.Errorf("the plan took %v to fail after the connection dropped", waited)
		}
		installThenRemove("applying again", apply("install"))
	})

	t.Run("the network is gone for a while and comes back", func(t *testing.T) {
		proxy.set("throttle")
		id := apply("install")
		downloading(id)
		proxy.set("hold")
		time.Sleep(20 * time.Second)
		proxy.set("pass")
		installThenRemove("the install after the outage", id)
	})

	t.Run("a command that hangs is stopped, and keep-awake follows it", func(t *testing.T) {
		penWritten := func() string { return strings.TrimSpace(tablet.run("stat -c %Y.%s /dev/input/event1")) }
		// Vellum's step never ends and prints nothing, as a download that waits forever would.
		// Written inside the tablet: a write from the host can reach the container late through Docker Desktop's file sharing.
		tablet.run("echo 100000 > /fake/step-seconds")
		defer tablet.run("echo 1 > /fake/step-seconds")
		before := penWritten()
		started := time.Now()
		id := apply("install")
		done := finished(id, stallLimit+2*time.Minute)
		t.Logf("after %v: %+v", time.Since(started).Round(time.Second), done)
		if done.Outcome != "failed" || !strings.Contains(done.Error, "went to sleep") { // the backend's stallMessage
			t.Fatalf("the hung install did not fail as stalled: %+v", done)
		}
		if took := time.Since(started); took < stallLimit {
			t.Errorf("stopped after %v, before the limit of %v", took, stallLimit)
		}
		// The bracket keeps pgrep from matching its own command line.
		if left := strings.TrimSpace(tablet.run("pgrep -f 'sleep 10000[0]' || true")); left != "" {
			t.Errorf("the hung command still runs: %s", left)
		}
		if penWritten() == before {
			t.Error("keep-awake never pulsed the pen while the install ran")
		}
		// Idle: keep-awake is off, so the tablet may sleep. It pulses every 20 s while on.
		time.Sleep(5 * time.Second)
		idle := penWritten()
		time.Sleep(45 * time.Second)
		if penWritten() != idle {
			t.Error("keep-awake still pulses with nothing running")
		}
	})
}
