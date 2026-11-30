//go:build remarkable

package main

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func trackAt(b *appLoadBridge, id string, last time.Time) {
	b.trackStart(callRequest{Method: "PackagesService.InstallPackages", Args: []json.RawMessage{json.RawMessage(`"` + id + `"`)}})
	b.mu.Lock()
	b.running[id].lastActivity = last
	b.mu.Unlock()
}

func stalled(b *appLoadBridge, id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	op, ok := b.running[id]
	return ok && op.Stalled
}

// An operation that has reported nothing for the limit is cancelled and announced; one that reports, or waits for an answer, is not.
func TestCheckStallsCancelsOnlySilentOperations(t *testing.T) {
	b, _ := newDemoBridge(t)
	frontend, messages, _ := attach(t, b)
	_ = frontend
	long := time.Now().Add(-2 * time.Minute)
	trackAt(b, "op-silent", long)
	trackAt(b, "op-busy", time.Now())
	trackAt(b, "op-asking", long)
	b.mu.Lock()
	b.running["op-asking"].Prompt = json.RawMessage(`{"id":"op-asking"}`)
	b.mu.Unlock()
	// Output from an operation counts as activity.
	trackAt(b, "op-talking", long)
	b.DispatchWailsEvent(&application.CustomEvent{Name: eventOperationOutput, Data: map[string]any{"id": "op-talking", "text": "Downloading…\n"}})

	b.checkStalls(time.Minute)

	msg := waitFor(t, messages, "op:stalled", isEvent(eventOperationStalled, "op-silent"))
	if !strings.Contains(msg.Contents, "went to sleep") {
		t.Errorf("op:stalled %s", msg.Contents)
	}
	if !stalled(b, "op-silent") {
		t.Error("the silent operation is not marked stalled")
	}
	for _, id := range []string{"op-busy", "op-asking", "op-talking"} {
		if stalled(b, id) {
			t.Errorf("%s was taken for stalled", id)
		}
	}
	// Once only.
	b.checkStalls(time.Minute)
	select {
	case m := <-drain(messages, isEvent(eventOperationStalled, "op-silent")):
		t.Errorf("announced twice: %s", m.Contents)
	case <-time.After(200 * time.Millisecond):
	}
}

// An answered question restarts the clock, so the time spent waiting on someone never counts.
func TestAnsweringAPromptRestartsTheStallClock(t *testing.T) {
	b, _ := newDemoBridge(t)
	trackAt(b, "op-answered", time.Now().Add(-2*time.Minute))
	b.mu.Lock()
	b.running["op-answered"].Prompt = json.RawMessage(`{"id":"op-answered"}`)
	b.mu.Unlock()
	b.clearPrompt(json.RawMessage(`"op-answered"`))
	b.checkStalls(time.Minute)
	if stalled(b, "op-answered") {
		t.Error("an operation just answered was taken for stalled")
	}
}

// A plan whose phase stalls fails, with a message that says what probably happened, instead of waiting for good.
func TestAStalledPhaseFailsThePlan(t *testing.T) {
	b, _ := newDemoBridge(t)
	_, messages, _ := attach(t, b)
	b.plans.mu.Lock()
	b.plans.current = &runningPlan{ID: "plan-stall", StartedAt: time.Now(), Done: []string{}}
	b.plans.mu.Unlock()
	waiter := make(chan phaseResult, 1)
	b.plans.mu.Lock()
	b.plans.waiters["plan-stall-install"] = waiter
	b.plans.mu.Unlock()
	b.plans.operationDone("plan-stall-install", json.RawMessage(`{"id":"plan-stall-install","ok":false,"canceled":true}`), true)
	if got := <-waiter; !got.stalled {
		t.Fatalf("the waiter got %+v", got)
	}

	// The whole path: the phase's operation is cancelled by the watchdog, and the plan ends as failed.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			b.mu.Lock()
			for _, op := range b.running {
				op.lastActivity = time.Now().Add(-time.Hour)
			}
			b.mu.Unlock()
			b.checkStalls(time.Minute)
			time.Sleep(5 * time.Millisecond)
		}
	}()
	b.plans.mu.Lock()
	b.plans.current = nil
	b.plans.mu.Unlock()
	res := call(t, b, "Backend.ApplyPlan", planRequest{Device: "rmppure", Install: []string{"qt-command-executor", "standalone-rm-sync", "tun", "xovi-message-broker"}})
	if res.Error != nil {
		t.Fatalf("ApplyPlan: %+v", res.Error)
	}
	var planID string
	json.Unmarshal(res.Result, &planID)
	done := waitPlanDone(t, messages, planID)
	if done.Outcome != "failed" || done.Phase != "install" || done.Error != stallMessage {
		t.Errorf("plan:done %+v", done)
	}
}

type fakePreventer struct {
	mu            sync.Mutex
	on            bool
	starts, stops int
}

func (f *fakePreventer) preventingSleep() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.on }
func (f *fakePreventer) startPreventSleep() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.on = true
	f.starts++
	return nil
}
func (f *fakePreventer) stopPreventSleep() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.on = false
	f.stops++
	return nil
}

// Keep-awake is on exactly while something runs and the setting allows it, and off when the backend stops, whoever turned it on.
func TestKeepAwakeOnlyWhileBusy(t *testing.T) {
	p := &fakePreventer{on: true} // as reManager's connect leaves it
	var mu sync.Mutex
	busy, enabled := false, true
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		keepAwakeWhileBusy(ctx, p, func() bool { mu.Lock(); defer mu.Unlock(); return busy }, func() bool { mu.Lock(); defer mu.Unlock(); return enabled }, 5*time.Millisecond)
		close(stopped)
	}()
	set := func(b, e bool) { mu.Lock(); busy, enabled = b, e; mu.Unlock() }
	expect := func(want bool, what string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for p.preventingSleep() != want {
			if time.Now().After(deadline) {
				t.Fatalf("%s: keep-awake is %v", what, !want)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	expect(false, "idle after connect")
	set(true, true)
	expect(true, "an operation runs")
	set(true, false)
	expect(false, "Prevent sleep is off")
	set(true, true)
	expect(true, "Prevent sleep is on again")
	set(false, true)
	expect(false, "the operation finished")
	set(true, true)
	expect(true, "another operation")
	cancel()
	<-stopped
	if p.preventingSleep() {
		t.Error("keep-awake is still on after the backend stopped")
	}
}

// A download cut off gets a sentence saying what probably happened; other errors are left alone.
func TestExplainNetworkError(t *testing.T) {
	for _, cut := range []string{
		"could not download through reManager: failed to download jq: context canceled",
		"could not download through reManager: failed to download APKINDEX: unexpected EOF",
		"failed to download micro: read tcp 10.0.0.2:5123->1.2.3.4:443: read: connection reset by peer",
		"failed to download jq: dial tcp: lookup packages.vellum.delivery: no such host",
	} {
		if got := explainNetworkError(cut); got != cut+"."+networkHint {
			t.Errorf("%q became %q", cut, got)
		}
	}
	for _, other := range []string{"", "ERROR: jq: simulated failure", "checksum not found for package: jq", "context canceled"} {
		if got := explainNetworkError(other); got != other {
			t.Errorf("%q became %q", other, got)
		}
	}
}
