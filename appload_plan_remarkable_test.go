//go:build remarkable

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"reManager/internal/appload"
)

func planArg(t *testing.T, req planRequest) []any {
	t.Helper()
	return []any{req}
}

func waitPlanDone(t *testing.T, messages <-chan appload.Message, planID string) planDoneEvent {
	t.Helper()
	msg := waitFor(t, messages, "plan:done", func(m appload.Message) bool {
		return isEvent(eventPlanDone, "")(m) && strings.Contains(m.Contents, `"planId":"`+planID+`"`)
	})
	var e struct{ Data planDoneEvent }
	json.Unmarshal([]byte(msg.Contents), &e)
	return e.Data
}

// A plan's phases run in the desktop's order (remove, upgrade, install), each as a tracked operation, announced by plan:phase.
func TestApplyPlanRunsThePhasesInOrder(t *testing.T) {
	b, _ := newDemoBridge(t)
	dir := t.TempDir()
	b.plans = newPlanRunner(b, filepath.Join(dir, "appload-last-plan.json"))
	frontend, messages, _ := attach(t, b)
	frontend.Write(appload.Message{Type: appload.TypeNewCoordinator, Contents: "1"})
	waitFor(t, messages, "hello", isEvent(eventBackendHello, ""))

	req := planRequest{Device: "rmppure", Remove: []string{"koreader"}, Upgrade: []string{"xovi"}}
	res := call(t, b, "Backend.ApplyPlan", planArg(t, req)...)
	if res.Error != nil {
		t.Fatalf("ApplyPlan: %+v", res.Error)
	}
	var planID string
	json.Unmarshal(res.Result, &planID)

	var phases []string
	waitFor(t, messages, "the remove phase", func(m appload.Message) bool {
		if !isEvent(eventPlanPhase, "")(m) {
			return false
		}
		var e struct{ Data planPhaseEvent }
		json.Unmarshal([]byte(m.Contents), &e)
		phases = append(phases, e.Data.Phase)
		return true
	})
	done := waitPlanDone(t, messages, planID)
	if done.Outcome != "succeeded" || !slices.Equal(done.Done, []string{"remove", "upgrade"}) {
		t.Errorf("plan:done %+v", done)
	}
	if phases[0] != "remove" {
		t.Errorf("first phase %v", phases)
	}

	var last planDoneEvent
	json.Unmarshal(callBackend(t, b, "Backend.LastPlan"), &last)
	if last.PlanID != planID || last.FinishedAt == nil {
		t.Errorf("LastPlan %+v", last)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "appload-last-plan.json")); err != nil || !strings.Contains(string(data), planID) {
		t.Errorf("not on disk: %v %s", err, data)
	}
	if reloaded := newPlanRunner(b, filepath.Join(dir, "appload-last-plan.json")); reloaded.lastDone() == nil || reloaded.lastDone().PlanID != planID {
		t.Error("a new runner does not read the last plan back")
	}
	callBackend(t, b, "Backend.ClearLastPlan")
	if got := callBackend(t, b, "Backend.LastPlan"); string(got) != "null" {
		t.Errorf("LastPlan after clear = %s", got)
	}
}

func TestPlanPhaseOrderFollowsInstallFirst(t *testing.T) {
	p := newPlanRunner(nil, "")
	names := func(phases []planPhase) []string {
		var out []string
		for _, ph := range phases {
			out = append(out, ph.name)
		}
		return out
	}
	if got := names(p.phases(planRequest{})); !slices.Equal(got, []string{"remove", "upgrade", "install"}) {
		t.Errorf("default order %v", got)
	}
	if got := names(p.phases(planRequest{InstallFirst: true})); !slices.Equal(got, []string{"install", "remove", "upgrade"}) {
		t.Errorf("install-first order %v", got)
	}
	install := p.phases(planRequest{Device: "rmpp", Install: []string{"a"}})[2]
	if args := install.args("op"); len(args) != 4 || args[0] != "op" || args[3] != "rmpp" {
		t.Errorf("install args %v", args)
	}
}

func TestApplyPlanRefusals(t *testing.T) {
	b, _ := newDemoBridge(t)
	if res := call(t, b, "Backend.ApplyPlan", planRequest{Device: "rmpp"}); res.Error == nil || !strings.Contains(res.Error.Message, "no changes") {
		t.Errorf("empty plan: %+v", res)
	}
	if res := call(t, b, "Backend.ApplyPlan", planRequest{Remove: []string{"a"}}); res.Error == nil {
		t.Errorf("plan without a device: %+v", res)
	}
	if res := call(t, b, "Backend.ApplyPlan"); res.Error == nil || res.Error.Kind != application.TypeError {
		t.Errorf("no argument: %+v", res)
	}
	b.plans.mu.Lock()
	b.plans.current = &runningPlan{ID: "busy"}
	b.plans.mu.Unlock()
	if res := call(t, b, "Backend.ApplyPlan", planRequest{Device: "rmpp", Remove: []string{"a"}}); res.Error == nil || res.Error.Message != errPlanRunning.Error() {
		t.Errorf("second plan: %+v", res)
	}
	if b.operationsRunning() != 1 {
		t.Error("a running plan does not count as running")
	}
	if b.idleFor(0) {
		t.Error("idle while a plan runs")
	}
}

// Stopping before a phase starts ends the plan as stopped without running further phases.
func TestStopPlanBeforeTheNextPhase(t *testing.T) {
	b, _ := newDemoBridge(t)
	_, messages, _ := attach(t, b)
	b.plans.mu.Lock()
	b.plans.current = &runningPlan{ID: "plan-stop", Stopping: true, StartedAt: time.Now()}
	b.plans.mu.Unlock()
	go b.plans.run("plan-stop", planRequest{Device: "rmppure", Remove: []string{"koreader"}})
	done := waitPlanDone(t, messages, "plan-stop")
	if done.Outcome != "stopped" || len(done.Done) != 0 {
		t.Errorf("plan:done %+v", done)
	}
	if b.plans.running() {
		t.Error("the plan still runs")
	}
	if res := call(t, b, "Backend.StopPlan", "plan-stop"); string(res.Result) != "false" {
		t.Errorf("StopPlan with nothing running = %s", res.Result)
	}
}

func promptEvent(id, title, primary string) *application.CustomEvent {
	return &application.CustomEvent{Name: eventOperationPrompt, Data: OperationPrompt{ID: id, Request: DialogRequest{Title: title, PrimaryAction: primary}}}
}

// With no frontend attached, a prompt gets its default button's answer, so a plan never waits on nobody.
func TestPromptsAreAnsweredWhenNoFrontendIsAttached(t *testing.T) {
	b, _ := newDemoBridge(t)
	frontend, messages, _ := attach(t, b)
	b.trackStart(callRequest{Method: "PackagesService.InstallPackages", Args: []json.RawMessage{json.RawMessage(`"op-auto"`)}})
	b.DispatchWailsEvent(promptEvent("op-auto", "Hashtable rebuilt", "start_with_mods"))
	auto := waitFor(t, messages, "the auto-answer", isEvent(eventAutoAnswered, "op-auto"))
	if !strings.Contains(auto.Contents, `"answer":"start_with_mods"`) {
		t.Errorf("auto-answer %s", auto.Contents)
	}
	b.mu.Lock()
	op := b.running["op-auto"]
	b.mu.Unlock()
	if op.Prompt != nil || op.AutoAnswered == nil || op.AutoAnswered.Title != "Hashtable rebuilt" {
		t.Errorf("tracked %+v", op)
	}

	// A prompt with no primary action is confirmed.
	b.trackStart(callRequest{Method: "PackagesService.InstallPackages", Args: []json.RawMessage{json.RawMessage(`"op-confirm"`)}})
	b.DispatchWailsEvent(promptEvent("op-confirm", "Build hashtable", ""))
	confirm := waitFor(t, messages, "the confirm", isEvent(eventAutoAnswered, "op-confirm"))
	if !strings.Contains(confirm.Contents, `"answer":"confirm"`) {
		t.Errorf("auto-answer %s", confirm.Contents)
	}
	_ = frontend
}

// While a frontend is attached it answers; once the last one leaves, the backend does.
func TestPromptWaitsForAnAttachedFrontendThenIsAnsweredWhenItLeaves(t *testing.T) {
	b, _ := newDemoBridge(t)
	frontend, messages, _ := attach(t, b)
	frontend.Write(appload.Message{Type: appload.TypeNewCoordinator, Contents: "1"})
	waitFor(t, messages, "hello", isEvent(eventBackendHello, ""))
	b.trackStart(callRequest{Method: "PackagesService.InstallPackages", Args: []json.RawMessage{json.RawMessage(`"op-wait"`)}})
	b.DispatchWailsEvent(promptEvent("op-wait", "Hashtable rebuilt", "start_with_mods"))
	time.Sleep(200 * time.Millisecond)
	b.mu.Lock()
	waiting := b.running["op-wait"].Prompt != nil
	b.mu.Unlock()
	if !waiting {
		t.Fatal("the backend answered while a frontend was attached")
	}
	frontend.Write(appload.Message{Type: appload.TypeLostCoordinator, Contents: "0"})
	waitFor(t, messages, "the auto-answer after the frontend left", isEvent(eventAutoAnswered, "op-wait"))
}
