//go:build remarkable

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Applying the staged changes. The desktop app runs a plan's phases (remove, upgrade, install) one after another from the frontend
// (ModsTab.tsx, runPlan). On the tablet the frontend can be gone before the plan is: "Close, keep installing" unloads it, and an
// install's xochitl restart kills it. So the daemon runs the phases, with the same order and stop rules, and reports through events:
//
//	plan:phase {planId, phase, operationId, names}       a phase starts; its operation then reports through op:* as usual
//	plan:done  {planId, outcome, phase, error, request}  outcome is succeeded, stopped or failed (then phase and error say where)
//
// Backend.LastPlan returns the last finished plan, kept on disk like the last operation.

const (
	eventPlanPhase = "plan:phase"
	eventPlanDone  = "plan:done"
)

// planRequest is what the frontend's plan.mjs applyRequest builds.
type planRequest struct {
	Device       string   `json:"device"`
	Remove       []string `json:"remove"`
	Upgrade      []string `json:"upgrade"`
	Install      []string `json:"install"`
	InstallFirst bool     `json:"installFirst"`
	// Planned lists every mod each phase touches, the solver's additions included; the frontend's progress list. Kept as given.
	Planned json.RawMessage `json:"planned,omitempty"`
}

type planPhaseEvent struct {
	PlanID      string   `json:"planId"`
	Phase       string   `json:"phase"`
	OperationID string   `json:"operationId"`
	Names       []string `json:"names"`
}

type planDoneEvent struct {
	PlanID  string      `json:"planId"`
	Outcome string      `json:"outcome"`
	Phase   string      `json:"phase,omitempty"`
	Error   string      `json:"error,omitempty"`
	Request planRequest `json:"request"`
	// Done lists the phases that completed.
	Done       []string   `json:"done"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	// Safety is the snapshot taken first and the interface check after (appload_safety_remarkable.go).
	Safety *planSafety `json:"safety,omitempty"`
}

// runningPlan is the plan in progress, as Backend.Status shows it.
type runningPlan struct {
	ID        string      `json:"id"`
	Request   planRequest `json:"request"`
	Phase     string      `json:"phase"`
	Operation string      `json:"operationId"`
	Done      []string    `json:"done"`
	StartedAt time.Time   `json:"startedAt"`
	Stopping  bool        `json:"stopping"`
}

// planRunner runs at most one plan at a time for a bridge.
type planRunner struct {
	b        *appLoadBridge
	lastPath string

	mu      sync.Mutex
	current *runningPlan
	last    *planDoneEvent
	waiters map[string]chan phaseResult
	// checking is set while the interface is watched after a plan; no new plan starts meanwhile.
	checking bool
}

// phaseResult is a phase's op:done, and whether the backend cancelled it for reporting nothing (watchStalls).
type phaseResult struct {
	data    json.RawMessage
	stalled bool
}

func newPlanRunner(b *appLoadBridge, lastPath string) *planRunner {
	p := &planRunner{b: b, lastPath: lastPath, waiters: map[string]chan phaseResult{}}
	if lastPath != "" {
		if data, err := os.ReadFile(lastPath); err == nil {
			var done planDoneEvent
			if json.Unmarshal(data, &done) == nil && done.PlanID != "" {
				p.last = &done
				// The daemon stopped while it was checking the interface (a reboot, say): the check never finished.
				if done.Safety != nil && (done.Safety.Health == "checking" || done.Safety.Health == "rolling-back") {
					done.Safety.Health = "interrupted"
					done.Safety.Message = "The check of the interface after these changes was interrupted, for example by a restart of the tablet. If something is wrong, restore the snapshot from before them in System."
				}
			}
		}
	}
	return p
}

// operationDone is called with every op:done, so a phase waiting on its operation can go on.
func (p *planRunner) operationDone(id string, data json.RawMessage, stalled bool) {
	p.mu.Lock()
	waiter, ok := p.waiters[id]
	delete(p.waiters, id)
	p.mu.Unlock()
	if ok {
		waiter <- phaseResult{data, stalled}
	}
}

func (p *planRunner) status() *runningPlan {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.current == nil {
		return nil
	}
	copied := *p.current
	copied.Done = append([]string(nil), p.current.Done...)
	return &copied
}

func (p *planRunner) lastDone() *planDoneEvent {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.last
}

func (p *planRunner) clearLast() {
	p.mu.Lock()
	p.last = nil
	p.mu.Unlock()
	if p.lastPath != "" {
		os.Remove(p.lastPath)
	}
}

func (p *planRunner) running() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.current != nil || p.checking
}

var errPlanRunning = errors.New("changes are already being applied")

// start begins a plan and returns its id; the plan runs in the background.
func (p *planRunner) start(req planRequest) (string, error) {
	if len(req.Remove)+len(req.Upgrade)+len(req.Install) == 0 {
		return "", errors.New("there are no changes to apply")
	}
	if req.Device == "" {
		return "", errors.New("the plan names no device")
	}
	if p.b.safety != nil && p.b.safety.busy() {
		return "", errors.New("a snapshot is being taken or restored; try again when it has finished")
	}
	p.mu.Lock()
	if p.checking {
		p.mu.Unlock()
		return "", errors.New("veManager is checking that the interface works after the last changes; try again in a few minutes")
	}
	if p.current != nil {
		p.mu.Unlock()
		return "", errPlanRunning
	}
	id := fmt.Sprintf("plan-%d", time.Now().UnixNano())
	p.current = &runningPlan{ID: id, Request: req, StartedAt: time.Now(), Done: []string{}}
	p.mu.Unlock()
	go p.run(id, req)
	return id, nil
}

// stop asks the plan to stop: the running phase's operation is cancelled and no further phase starts. It reports whether a plan ran.
func (p *planRunner) stop(id string) bool {
	p.mu.Lock()
	current := p.current
	if current == nil || (id != "" && current.ID != id) {
		p.mu.Unlock()
		return false
	}
	current.Stopping = true
	operation := current.Operation
	p.mu.Unlock()
	if operation != "" && p.b.services != nil {
		p.b.services.operations.CancelOperation(operation)
	}
	return true
}

type planPhase struct {
	name   string
	names  []string
	method string
	args   func(opID string) []any
}

func (p *planRunner) phases(req planRequest) []planPhase {
	remove := planPhase{"remove", req.Remove, "PackagesService.UninstallPackages", func(op string) []any { return []any{op, req.Remove, req.Device} }}
	upgrade := planPhase{"upgrade", req.Upgrade, "PackagesService.RunPackageUpgrade", func(op string) []any { return []any{op, req.Upgrade} }}
	install := planPhase{"install", req.Install, "PackagesService.InstallPackages", func(op string) []any { return []any{op, req.Install, req.Install, req.Device} }}
	if req.InstallFirst {
		return []planPhase{install, remove, upgrade}
	}
	return []planPhase{remove, upgrade, install}
}

func (p *planRunner) run(id string, req planRequest) {
	done := planDoneEvent{PlanID: id, Outcome: "succeeded", Request: req, Done: []string{}}
	p.mu.Lock()
	done.StartedAt = p.current.StartedAt
	p.mu.Unlock()

	baseline, mode := 0, watchXochitl
	if p.b.safety != nil {
		done.Safety, mode, baseline = p.b.safety.before(id)
	}

	for _, phase := range p.phases(req) {
		if len(phase.names) == 0 {
			continue
		}
		p.mu.Lock()
		stopping := p.current.Stopping
		p.mu.Unlock()
		if stopping {
			done.Outcome = "stopped"
			break
		}
		result, err := p.runPhase(id, phase)
		if err != nil {
			done.Outcome, done.Phase, done.Error = "failed", phase.name, err.Error()
			break
		}
		var outcome struct {
			OK       bool   `json:"ok"`
			Canceled bool   `json:"canceled"`
			Error    string `json:"error"`
		}
		json.Unmarshal(result.data, &outcome)
		if result.stalled {
			done.Outcome, done.Phase, done.Error = "failed", phase.name, stallMessage
			break
		}
		if outcome.Canceled {
			done.Outcome = "stopped"
			break
		}
		if !outcome.OK {
			done.Outcome, done.Phase, done.Error = "failed", phase.name, explainNetworkError(outcome.Error)
			if done.Error == "" {
				done.Error = "The operation did not complete."
			}
			break
		}
		done.Done = append(done.Done, phase.name)
		p.mu.Lock()
		p.current.Done = append(p.current.Done, phase.name)
		p.mu.Unlock()
	}

	now := time.Now()
	done.FinishedAt = &now
	check := done.Safety != nil && done.Safety.Health == "checking"
	if check && len(done.Done) == 0 && done.Outcome != "failed" {
		// Nothing was changed, so there is nothing to check.
		done.Safety.Health, check = "not-needed", false
	}
	p.mu.Lock()
	p.current = nil
	p.last = &done
	p.checking = check
	p.mu.Unlock()
	p.save(&done)
	p.b.DispatchWailsEvent(&application.CustomEvent{Name: eventPlanDone, Data: done})
	log.Printf("plan %s %s", id, done.Outcome)
	if check {
		go func() {
			p.b.safety.after(id, done.Safety, mode, baseline, func() {
				p.mu.Lock()
				copied := done
				safetyCopy := *done.Safety
				copied.Safety = &safetyCopy
				p.last = &copied
				p.mu.Unlock()
				p.save(&copied)
				p.b.DispatchWailsEvent(&application.CustomEvent{Name: eventPlanSafety, Data: copied})
				log.Printf("plan %s safety %s", id, safetyCopy.Health)
			})
			p.mu.Lock()
			p.checking = false
			p.mu.Unlock()
		}()
	}
}

// runPhase starts the phase's operation through the bridge, so it is tracked like a frontend's call, and waits for its op:done.
func (p *planRunner) runPhase(planID string, phase planPhase) (phaseResult, error) {
	opID := planID + "-" + phase.name
	waiter := make(chan phaseResult, 1)
	p.mu.Lock()
	p.waiters[opID] = waiter
	p.current.Phase, p.current.Operation = phase.name, opID
	p.mu.Unlock()
	p.b.DispatchWailsEvent(&application.CustomEvent{Name: eventPlanPhase, Data: planPhaseEvent{PlanID: planID, Phase: phase.name, OperationID: opID, Names: phase.names}})

	args := make([]json.RawMessage, 0, 4)
	for _, arg := range phase.args(opID) {
		data, _ := json.Marshal(arg)
		args = append(args, data)
	}
	if res := p.b.call(callRequest{Method: phase.method, Args: args}); res.Error != nil {
		p.mu.Lock()
		delete(p.waiters, opID)
		p.mu.Unlock()
		return phaseResult{}, errors.New(res.Error.Message)
	}
	return <-waiter, nil
}

func (p *planRunner) save(done *planDoneEvent) {
	if p.lastPath == "" {
		return
	}
	data, err := json.Marshal(done)
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(p.lastPath), 0o700)
	tmp := p.lastPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err == nil {
		os.Rename(tmp, p.lastPath)
	}
}

// Unattended prompts. An operation can stop on a question (the hashtable rebuild, how to start the interface after it). With no frontend
// attached nobody can answer it, and the plan would wait forever, so the daemon answers it the way the dialog's default button would:
// its primary action, else confirm. The answer is kept with the operation (autoAnswered) and announced as backend:auto-answered.

const eventAutoAnswered = "backend:auto-answered"

type autoAnswer struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Answer string `json:"answer"`
}

// defaultAnswer is the answer a prompt's default button gives.
func defaultAnswer(prompt json.RawMessage) (title, answer string) {
	var p struct {
		Request DialogRequest `json:"request"`
	}
	json.Unmarshal(prompt, &p)
	if p.Request.PrimaryAction != "" {
		return p.Request.Title, p.Request.PrimaryAction
	}
	return p.Request.Title, "confirm"
}
