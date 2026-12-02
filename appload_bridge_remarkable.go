//go:build remarkable

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"reManager/internal/appload"
)

// The message types between the QML frontend and this backend, on top of AppLoad's own (negative) ones and appload.TypePart.
// Payloads are JSON with the shapes the Wails bindings give the desktop frontend, so the services' types are the protocol.
const (
	// msgCall, frontend to backend: {"id": n, "method": "PackagesService.GetPackages", "args": [...]}, args as in frontend/bindings.
	msgCall int32 = 1
	// msgResult, backend to frontend: {"id": n, "result": ...} or {"id": n, "error": {"message", "cause", "kind"}}, Wails' CallError.
	msgResult int32 = 2
	// msgEvent, backend to frontend: {"name": "op:done", "data": ...}, every event the services emit, as Wails sends them.
	msgEvent int32 = 3
)

// eventBackendHello is sent when a frontend attaches, so it knows the backend is up and which version it runs.
const eventBackendHello = "backend:hello"

type callRequest struct {
	ID     int64             `json:"id"`
	Method string            `json:"method"`
	Args   []json.RawMessage `json:"args"`
}

type callResult struct {
	ID     int64                  `json:"id"`
	Result json.RawMessage        `json:"result,omitempty"`
	Error  *application.CallError `json:"error,omitempty"`
}

type backendHello struct {
	Version    string `json:"version"`
	Frontends  int    `json:"frontends"`
	Operations int    `json:"operations"`
}

// trackedOperation is what the backend remembers of an operation from its call and events, so a frontend that attaches later (after a
// xochitl restart, or after "Close, keep installing") can show it: the running ones through Backend.Status, the last finished one
// through Backend.LastOperation, which survives a restart of the backend too.
type trackedOperation struct {
	ID         string            `json:"id"`
	Method     string            `json:"method,omitempty"`
	Args       []json.RawMessage `json:"args,omitempty"`
	StartedAt  time.Time         `json:"startedAt"`
	Output     string            `json:"output"`
	Progress   json.RawMessage   `json:"progress,omitempty"`
	Prompt     json.RawMessage   `json:"prompt,omitempty"`
	FinishedAt *time.Time        `json:"finishedAt,omitempty"`
	Result     json.RawMessage   `json:"result,omitempty"`
	// AutoAnswered is set when the backend answered a prompt because no frontend was attached.
	AutoAnswered *autoAnswer `json:"autoAnswered,omitempty"`
	// Stalled is set when the backend cancelled the operation because it reported nothing for too long (watchStalls).
	Stalled bool `json:"stalled,omitempty"`
	// lastActivity is when the operation last reported something or was answered, on the monotonic clock.
	lastActivity time.Time
}

// maxTrackedOutput keeps the tail of an operation's output; the full log is in reManager's command logs.
const maxTrackedOutput = 32 * 1024

// operationMethods start an operation whose id is their first argument; it reports through op:* events.
var operationMethods = map[string]bool{
	"PackagesService.InstallPackages":       true,
	"PackagesService.UninstallPackages":     true,
	"PackagesService.RunPackageUpgrade":     true,
	"PackagesService.RunUpgrade":            true,
	"PackagesService.RunMaintenanceCommand": true,
	"PackagesService.RunSystemTask":         true,
	"PackagesService.RunReenable":           true,
	"DeviceService.SetDeviceTimezone":       true,
	"ConfigService.RestartXochitl":          true,
	"ConfigService.RescanLibrary":           true,
	"ConfigService.SetSleepScreen":          true,
	"ConfigService.ResetSleepScreen":        true,
}

// backendMethods are answered by the bridge itself, not a service.
var backendMethods = []string{
	"Backend.Status",
	"Backend.LastOperation",
	"Backend.ClearLastOperation",
	"Backend.ApplyPlan",
	"Backend.StopPlan",
	"Backend.LastPlan",
	"Backend.ClearLastPlan",
	"Backend.LocalPackageInfo",
}

type backendStatus struct {
	Version    string              `json:"version"`
	Frontends  int                 `json:"frontends"`
	Operations []*trackedOperation `json:"operations"`
	Plan       *runningPlan        `json:"plan"`
}

// appLoadBridge connects frontends to the services: it is the Wails app's transport, so every emitted event becomes a message to every
// attached frontend, and it calls the allowed service methods through Wails' own bindings, so arguments, results and errors are encoded
// exactly as for the desktop frontend. Frontends come and go (each AppLoad session reaches it through its own relay); it outlives them.
type appLoadBridge struct {
	ctx      context.Context
	bindings *application.Bindings
	services *services
	allowed  map[string]bool
	// safety takes snapshots and checks the interface after a plan; nil without a state directory.
	safety *safety
	// lastPath is where the last finished operation is kept; empty keeps it in memory only.
	lastPath string
	plans    *planRunner

	mu         sync.Mutex
	conns      map[*appload.Conn]int // frontends attached through each connection, from AppLoad's coordinator counts
	running    map[string]*trackedOperation
	// finished remembers operations that ended, so output arriving just after an op:done does not start tracking them again (which
	// kept the daemon waiting for an operation that would never finish).
	finished map[string]time.Time
	last       *trackedOperation
	lastActive time.Time
}

// bindingPrefix is the package part of the names Wails binds methods under: "main" in the binary, the import path in a test build.
var bindingPrefix = reflect.TypeFor[PackagesService]().PkgPath() + "."

// newAppLoadBridge keeps the last operation and plan as files in stateDir; an empty stateDir keeps them in memory only.
func newAppLoadBridge(ctx context.Context, stateDir string) *appLoadBridge {
	allowed := make(map[string]bool, len(appLoadMethods))
	for _, name := range appLoadMethods {
		allowed[name] = true
	}
	b := &appLoadBridge{
		ctx: ctx, allowed: allowed,
		conns: map[*appload.Conn]int{}, running: map[string]*trackedOperation{}, finished: map[string]time.Time{}, lastActive: time.Now(),
	}
	planPath := ""
	if stateDir != "" {
		b.lastPath = filepath.Join(stateDir, "appload-last-operation.json")
		planPath = filepath.Join(stateDir, "appload-last-plan.json")
	}
	b.plans = newPlanRunner(b, planPath)
	if stateDir != "" {
		b.safety = newSafety(b, stateDir)
	}
	b.loadLast()
	return b
}

// bind registers the services' methods. It must run after application.New, which the bindings log through.
func (b *appLoadBridge) bind(s *services) error {
	b.services = s
	b.bindings = application.NewBindings(nil, nil)
	for _, service := range []application.Service{
		application.NewService(s.packages),
		application.NewService(s.operations),
		application.NewService(s.device),
		application.NewService(s.config),
		application.NewService(s.system),
		application.NewService(s.connection),
		// For OSService.GetAvailableOSVersions (the System view's OS update review); the allowlist still decides what is callable.
		application.NewService(s.os),
	} {
		if err := b.bindings.Add(service); err != nil {
			return err
		}
	}
	for _, name := range appLoadMethods {
		if b.bindings.Get(&application.CallOptions{MethodName: bindingPrefix + name}) == nil {
			return fmt.Errorf("allowed method %s does not exist", name)
		}
	}
	for name := range operationMethods {
		if !b.allowed[name] {
			return fmt.Errorf("operation method %s is not allowed", name)
		}
	}
	return nil
}

func encode(msgType int32, payload any) (appload.Message, bool) {
	data, err := json.Marshal(payload)
	if err != nil {
		log.Printf("appload: encode message %d: %v", msgType, err)
		return appload.Message{}, false
	}
	return appload.Message{Type: msgType, Contents: string(data)}, true
}

func sendTo(conn *appload.Conn, msgType int32, payload any) {
	if msg, ok := encode(msgType, payload); ok {
		if err := conn.Write(msg); err != nil {
			log.Printf("appload: send message %d: %v", msgType, err)
		}
	}
}

// broadcast sends to every attached connection.
func (b *appLoadBridge) broadcast(msgType int32, payload any) {
	msg, ok := encode(msgType, payload)
	if !ok {
		return
	}
	b.mu.Lock()
	conns := make([]*appload.Conn, 0, len(b.conns))
	for conn := range b.conns {
		conns = append(conns, conn)
	}
	b.mu.Unlock()
	for _, conn := range conns {
		if err := conn.Write(msg); err != nil {
			log.Printf("appload: send message %d: %v", msgType, err)
		}
	}
}

// serve handles one connection's messages until it ends. terminated reports AppLoad's terminate, as opposed to the connection dropping
// (the relay dying with xochitl, say).
func (b *appLoadBridge) serve(conn *appload.Conn) (terminated bool, err error) {
	b.mu.Lock()
	b.conns[conn] = 0
	b.lastActive = time.Now()
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.conns, conn)
		b.lastActive = time.Now()
		b.mu.Unlock()
		b.answerPendingPromptsIfAlone()
	}()
	var calls sync.WaitGroup
	defer calls.Wait()
	for {
		msg, err := conn.Read()
		if err != nil {
			return false, err
		}
		switch msg.Type {
		case appload.TypeTerminate:
			return true, nil
		case appload.TypeNewCoordinator, appload.TypeLostCoordinator:
			frontends, _ := strconv.Atoi(msg.Contents)
			b.mu.Lock()
			b.conns[conn] = frontends
			b.lastActive = time.Now()
			operations := len(b.running)
			b.mu.Unlock()
			if msg.Type == appload.TypeNewCoordinator {
				sendTo(conn, msgEvent, &application.CustomEvent{Name: eventBackendHello, Data: backendHello{Version: version, Frontends: frontends, Operations: operations}})
			} else {
				b.answerPendingPromptsIfAlone()
			}
		case msgCall:
			var req callRequest
			if err := json.Unmarshal([]byte(msg.Contents), &req); err != nil {
				log.Printf("appload: bad call %q: %v", msg.Contents, err)
				continue
			}
			// Concurrently, as Wails runs each binding call: an operation's method returns at once, but a query such as SimulateInstall can take seconds.
			calls.Add(1)
			go func() {
				defer calls.Done()
				sendTo(conn, msgResult, b.call(req))
			}()
		default:
			log.Printf("appload: ignoring message type %d", msg.Type)
		}
	}
}

func (b *appLoadBridge) call(req callRequest) callResult {
	if slices.Contains(backendMethods, req.Method) {
		return b.callBackend(req)
	}
	if slices.Contains(safetyMethods, req.Method) {
		result, err := b.callSafety(req.Method, req.Args)
		if err != nil {
			log.Printf("%s: %v", req.Method, err)
			return callResult{ID: req.ID, Error: &application.CallError{Message: err.Error(), Kind: application.RuntimeError}}
		}
		data, _ := json.Marshal(result)
		return callResult{ID: req.ID, Result: data}
	}
	if !b.allowed[req.Method] {
		return callResult{ID: req.ID, Error: &application.CallError{Message: "unknown method: " + req.Method, Kind: application.ReferenceError}}
	}
	method := b.bindings.Get(&application.CallOptions{MethodName: bindingPrefix + req.Method})
	if method == nil {
		return callResult{ID: req.ID, Error: &application.CallError{Message: "unknown method: " + req.Method, Kind: application.ReferenceError}}
	}
	if operationMethods[req.Method] {
		b.trackStart(req)
	}
	if req.Method == "OperationsService.RespondToOperation" && len(req.Args) > 0 {
		b.clearPrompt(req.Args[0])
	}
	result, err := method.Call(b.ctx, req.Args)
	if err != nil {
		cerr, ok := err.(*application.CallError)
		if !ok {
			cerr = &application.CallError{Message: err.Error(), Kind: application.RuntimeError}
		}
		if operationMethods[req.Method] {
			b.trackAbandon(req)
		}
		return callResult{ID: req.ID, Error: cerr}
	}
	data, err := json.Marshal(result)
	if err != nil {
		return callResult{ID: req.ID, Error: &application.CallError{Message: "could not encode the result: " + err.Error(), Kind: application.RuntimeError}}
	}
	return callResult{ID: req.ID, Result: data}
}

func (b *appLoadBridge) callBackend(req callRequest) callResult {
	var result any
	switch req.Method {
	case "Backend.ApplyPlan":
		var plan planRequest
		if len(req.Args) != 1 || json.Unmarshal(req.Args[0], &plan) != nil {
			return callResult{ID: req.ID, Error: &application.CallError{Message: "Backend.ApplyPlan expects one plan", Kind: application.TypeError}}
		}
		id, err := b.plans.start(plan)
		if err != nil {
			return callResult{ID: req.ID, Error: &application.CallError{Message: err.Error(), Kind: application.RuntimeError}}
		}
		result = id
	case "Backend.StopPlan":
		var id string
		if len(req.Args) > 0 {
			json.Unmarshal(req.Args[0], &id)
		}
		result = b.plans.stop(id)
	case "Backend.LocalPackageInfo":
		var name string
		if len(req.Args) != 1 || json.Unmarshal(req.Args[0], &name) != nil {
			return callResult{ID: req.ID, Error: &application.CallError{Message: "Backend.LocalPackageInfo expects a package name", Kind: application.TypeError}}
		}
		info, err := b.localPackageInfo(name)
		if err != nil {
			return callResult{ID: req.ID, Error: &application.CallError{Message: err.Error(), Kind: application.RuntimeError}}
		}
		result = info
	case "Backend.LastPlan":
		if last := b.plans.lastDone(); last != nil {
			result = last
		}
	case "Backend.ClearLastPlan":
		b.plans.clearLast()
	case "Backend.Status":
		result = b.status()
	case "Backend.LastOperation":
		b.mu.Lock()
		result = b.last
		b.mu.Unlock()
	case "Backend.ClearLastOperation":
		b.mu.Lock()
		b.last = nil
		b.mu.Unlock()
		if b.lastPath != "" {
			os.Remove(b.lastPath)
		}
	}
	data, _ := json.Marshal(result)
	return callResult{ID: req.ID, Result: data}
}

func (b *appLoadBridge) status() backendStatus {
	b.mu.Lock()
	defer b.mu.Unlock()
	status := backendStatus{Version: version, Operations: []*trackedOperation{}}
	for _, frontends := range b.conns {
		status.Frontends += frontends
	}
	for _, op := range b.running {
		copied := *op
		status.Operations = append(status.Operations, &copied)
	}
	slices.SortFunc(status.Operations, func(a, c *trackedOperation) int { return a.StartedAt.Compare(c.StartedAt) })
	status.Plan = b.plans.status()
	return status
}

// frontends is how many frontends are attached, across relays, from AppLoad's coordinator counts. Caller holds mu.
func (b *appLoadBridge) frontendsLocked() int {
	n := 0
	for _, frontends := range b.conns {
		n += frontends
	}
	return n
}

// answerPendingPromptsIfAlone answers every waiting prompt once no frontend is left to answer it.
func (b *appLoadBridge) answerPendingPromptsIfAlone() {
	b.mu.Lock()
	var waiting []string
	if b.frontendsLocked() == 0 {
		for id, op := range b.running {
			if op.Prompt != nil {
				waiting = append(waiting, id)
			}
		}
	}
	b.mu.Unlock()
	for _, id := range waiting {
		b.autoAnswer(id)
	}
}

func (b *appLoadBridge) autoAnswer(id string) {
	b.mu.Lock()
	op, ok := b.running[id]
	if !ok || op.Prompt == nil || b.frontendsLocked() > 0 {
		b.mu.Unlock()
		return
	}
	title, answer := defaultAnswer(op.Prompt)
	op.Prompt, op.lastActivity = nil, time.Now()
	auto := &autoAnswer{ID: id, Title: title, Answer: answer}
	op.AutoAnswered = auto
	b.mu.Unlock()
	log.Printf("no frontend attached: answered %q for operation %s with %q", title, id, answer)
	if b.services != nil {
		b.services.operations.RespondToOperation(id, answer)
	}
	b.broadcast(msgEvent, &application.CustomEvent{Name: eventAutoAnswered, Data: auto})
}

// idle reports whether no operation runs and no frontend has been attached for at least d.
func (b *appLoadBridge) idleFor(d time.Duration) bool {
	planRunning := b.plans.running()
	b.mu.Lock()
	defer b.mu.Unlock()
	return !planRunning && len(b.running) == 0 && len(b.conns) == 0 && time.Since(b.lastActive) >= d
}

// operationsRunning counts running operations, and a plan between its phases as one.
func (b *appLoadBridge) operationsRunning() int {
	planRunning := b.plans.running()
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(b.running)
	if n == 0 && planRunning {
		n = 1
	}
	return n
}

func opID(raw json.RawMessage) string {
	var id string
	json.Unmarshal(raw, &id)
	return id
}

func (b *appLoadBridge) trackStart(req callRequest) {
	if len(req.Args) == 0 {
		return
	}
	id := opID(req.Args[0])
	if id == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if op, ok := b.running[id]; ok {
		// Its first event can beat the call's return, so the operation may already be tracked.
		op.Method, op.Args = req.Method, req.Args
		return
	}
	now := time.Now()
	b.running[id] = &trackedOperation{ID: id, Method: req.Method, Args: req.Args, StartedAt: now, lastActivity: now}
}

// trackAbandon forgets an operation whose method refused its arguments, so it never started.
func (b *appLoadBridge) trackAbandon(req callRequest) {
	if len(req.Args) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.running, opID(req.Args[0]))
}

func (b *appLoadBridge) clearPrompt(raw json.RawMessage) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if op, ok := b.running[opID(raw)]; ok {
		op.Prompt, op.lastActivity = nil, time.Now()
	}
}

// observe updates the tracked operations from an op:* event.
func (b *appLoadBridge) observe(event *application.CustomEvent) {
	var head struct {
		ID string `json:"id"`
	}
	data, err := json.Marshal(event.Data)
	if err != nil || json.Unmarshal(data, &head) != nil || head.ID == "" {
		return
	}
	b.mu.Lock()
	op, ok := b.running[head.ID]
	if !ok {
		if _, ended := b.finished[head.ID]; ended {
			b.mu.Unlock()
			return
		}
		op = &trackedOperation{ID: head.ID, StartedAt: time.Now()}
		b.running[head.ID] = op
	}
	b.lastActive = time.Now()
	op.lastActivity = b.lastActive
	var finished *trackedOperation
	prompted := false
	switch event.Name {
	case eventOperationOutput:
		var out struct {
			Text string `json:"text"`
		}
		json.Unmarshal(data, &out)
		op.Output += out.Text
		if len(op.Output) > maxTrackedOutput {
			op.Output = op.Output[len(op.Output)-maxTrackedOutput:]
		}
	case eventOperationProgress:
		op.Progress = data
	case eventOperationPrompt:
		op.Prompt = data
		prompted = b.frontendsLocked() == 0
	case eventOperationDone:
		now := time.Now()
		op.FinishedAt, op.Result, op.Prompt = &now, data, nil
		delete(b.running, head.ID)
		for id, at := range b.finished {
			if time.Since(at) > time.Hour {
				delete(b.finished, id)
			}
		}
		b.finished[head.ID] = now
		b.last = op
		copied := *op
		finished = &copied
	}
	b.mu.Unlock()
	if finished != nil {
		b.saveLast(finished)
		b.plans.operationDone(head.ID, finished.Result, finished.Stalled)
	}
	if prompted {
		// After the event has gone out, so a frontend attaching meanwhile sees the prompt it was answered for.
		go b.autoAnswer(head.ID)
	}
}

func (b *appLoadBridge) loadLast() {
	if b.lastPath == "" {
		return
	}
	data, err := os.ReadFile(b.lastPath)
	if err != nil {
		return
	}
	var op trackedOperation
	if json.Unmarshal(data, &op) == nil && op.ID != "" {
		b.last = &op
	}
}

// saveLast writes the finished operation through a temporary file, so a crash mid-write never leaves a torn file.
func (b *appLoadBridge) saveLast(op *trackedOperation) {
	if b.lastPath == "" {
		return
	}
	data, err := json.Marshal(op)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(b.lastPath), 0o700); err != nil {
		log.Printf("appload: save last operation: %v", err)
		return
	}
	tmp := b.lastPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		log.Printf("appload: save last operation: %v", err)
		return
	}
	if err := os.Rename(tmp, b.lastPath); err != nil {
		log.Printf("appload: save last operation: %v", err)
	}
}

// The application.Transport and event listener the Wails app hands every emitted event to, serially in emit order.
func (b *appLoadBridge) Start(context.Context, *application.MessageProcessor) error { return nil }
func (b *appLoadBridge) JSClient() []byte                                           { return nil }
func (b *appLoadBridge) Stop() error                                                { return nil }

func (b *appLoadBridge) DispatchWailsEvent(event *application.CustomEvent) {
	switch event.Name {
	case eventOperationOutput, eventOperationProgress, eventOperationPrompt, eventOperationHook, eventOperationDone:
		b.observe(event)
	}
	b.broadcast(msgEvent, event)
}
