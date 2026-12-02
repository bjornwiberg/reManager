//go:build remarkable

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/unix"

	"reManager/internal/appload"
)

// Wails keeps one app per process (application.New returns the first one again), so the tests share one whose transport forwards events
// to the current test's bridge.
type forwardingTransport struct {
	mu     sync.Mutex
	bridge *appLoadBridge
}

func (f *forwardingTransport) Start(context.Context, *application.MessageProcessor) error { return nil }
func (f *forwardingTransport) JSClient() []byte                                           { return nil }
func (f *forwardingTransport) Stop() error                                                { return nil }
func (f *forwardingTransport) DispatchWailsEvent(event *application.CustomEvent) {
	f.mu.Lock()
	bridge := f.bridge
	f.mu.Unlock()
	if bridge != nil {
		bridge.DispatchWailsEvent(event)
	}
}

var (
	testTransport = &forwardingTransport{}
	testAppOnce   sync.Once
	testApp       *application.App
)

// newDemoBridge wires a bridge to services in demo mode, which answer without a tablet.
func newDemoBridge(t *testing.T) (*appLoadBridge, *services) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	bridge := newAppLoadBridge(ctx, "")
	testAppOnce.Do(func() {
		testApp = application.New(application.Options{Name: "reManager-bridge-test", Transport: testTransport})
	})
	app := testApp
	testTransport.mu.Lock()
	testTransport.bridge = bridge
	testTransport.mu.Unlock()
	c := &core{wails: app, demo: true, demoPackages: testDemoPackages()}
	s := newServices(c)
	c.startup(ctx)
	if err := bridge.bind(s); err != nil {
		t.Fatal(err)
	}
	return bridge, s
}

func call(t *testing.T, b *appLoadBridge, method string, args ...any) callResult {
	t.Helper()
	raw := make([]json.RawMessage, len(args))
	for i, arg := range args {
		data, err := json.Marshal(arg)
		if err != nil {
			t.Fatal(err)
		}
		raw[i] = data
	}
	return b.call(callRequest{ID: 7, Method: method, Args: raw})
}

func TestAllowedMethodsAreUniqueAndBound(t *testing.T) {
	seen := map[string]bool{}
	for _, name := range appLoadMethods {
		if seen[name] {
			t.Errorf("%s is listed twice", name)
		}
		seen[name] = true
	}
	newDemoBridge(t) // bind fails if an allowed method does not exist
}

// Every allowed method is one the desktop frontend calls too, under the same name, so the generated bindings document the arguments.
func TestAllowedMethodsAreInTheFrontendBindings(t *testing.T) {
	for _, name := range appLoadMethods {
		service, method, _ := strings.Cut(name, ".")
		data, err := os.ReadFile(filepath.Join("frontend", "bindings", "reManager", strings.ToLower(service)+".ts"))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !regexp.MustCompile(`export function ` + method + `\(`).Match(data) {
			t.Errorf("%s is not in frontend/bindings", name)
		}
	}
}

func TestRefusesMethodsOutsideV1(t *testing.T) {
	b, _ := newDemoBridge(t)
	for _, method := range []string{
		"ShellService.StartShell",
		"FilesService.ListDirectory",
		"ConnectionService.Connect",
		"ConnectionService.SaveDevice",
		"OSService.SwitchBootPartition",
		"PackagesService.BootstrapVellum",
		"SupportService.SendSupportBundle",
		"main.PackagesService.GetPackages",
		"",
	} {
		res := call(t, b, method)
		if res.Error == nil || res.Error.Kind != application.ReferenceError || res.Result != nil {
			t.Errorf("%q = %+v, want a ReferenceError", method, res)
		}
	}
}

// methodCase calls one allowed method through the bridge and, where it answers without side effects, directly; the JSON must match.
type methodCase struct {
	method string
	args   []any
	direct func(s *services) (any, error)
}

func readCases() []methodCase {
	one := func(v any) (any, error) { return v, nil }
	return []methodCase{
		{"PackagesService.CatalogLoadFailed", nil, func(s *services) (any, error) { return one(s.packages.CatalogLoadFailed()) }},
		{"PackagesService.GetFavorites", nil, func(s *services) (any, error) { return one(s.packages.GetFavorites()) }},
		{"PackagesService.GetFollows", nil, func(s *services) (any, error) { return one(s.packages.GetFollows()) }},
		{"PackagesService.GetInstalledPackagesWithVersions", nil, func(s *services) (any, error) { return s.packages.GetInstalledPackagesWithVersions() }},
		{"PackagesService.GetInstalledPackagesWithOsCheck", nil, func(s *services) (any, error) { return s.packages.GetInstalledPackagesWithOsCheck() }},
		{"PackagesService.GetPackageCompatibilityStatus", nil, func(s *services) (any, error) { return one(s.packages.GetPackageCompatibilityStatus()) }},
		{"PackagesService.GetPackageConflicts", []any{map[string]string{"xovi": "0.2.4"}, []string{"koreader"}, "rmppure", demoFirmware}, func(s *services) (any, error) {
			return one(s.packages.GetPackageConflicts(map[string]string{"xovi": "0.2.4"}, []string{"koreader"}, "rmppure", demoFirmware))
		}},
		{"PackagesService.GetAllMaintenanceCommands", nil, func(s *services) (any, error) { return one(s.packages.GetAllMaintenanceCommands()) }},
		{"PackagesService.GetSystemTasksInfo", nil, func(s *services) (any, error) { return one(s.packages.GetSystemTasksInfo()) }},
		{"OperationsService.PendingOperationPrompt", nil, func(s *services) (any, error) { return one(s.operations.PendingOperationPrompt()) }},
		{"DeviceService.GetDeviceInfo", nil, func(s *services) (any, error) { return one(s.device.GetDeviceInfo()) }},
		{"DeviceService.GetDeviceArchitecture", []any{"rmppure"}, func(s *services) (any, error) { return one(s.device.GetDeviceArchitecture("rmppure")) }},
		{"DeviceService.GetUpdateServiceStatus", nil, func(s *services) (any, error) { return s.device.GetUpdateServiceStatus() }},
		{"DeviceService.GetXochitlStatus", nil, func(s *services) (any, error) { return s.device.GetXochitlStatus() }},
		{"DeviceService.GetXochitlStatusQuick", nil, func(s *services) (any, error) { return s.device.GetXochitlStatusQuick() }},
		{"DeviceService.CheckHashtabVersion", nil, func(s *services) (any, error) { return s.device.CheckHashtabVersion() }},
		{"DeviceService.GetTimezoneStatus", nil, func(s *services) (any, error) { return s.device.GetTimezoneStatus() }},
		{"ConfigService.IsSleepScreenSupported", nil, func(s *services) (any, error) { return s.config.IsSleepScreenSupported() }},
		{"ConfigService.GetSleepScreen", nil, func(s *services) (any, error) { return s.config.GetSleepScreen() }},
		{"SystemService.GetAppVersion", nil, func(s *services) (any, error) { return one(s.system.GetAppVersion()) }},
		{"SystemService.GetSettings", nil, func(s *services) (any, error) { return one(s.system.GetSettings()) }},
		{"ConnectionService.GetCurrentConnection", nil, func(s *services) (any, error) { return one(s.connection.GetCurrentConnection()) }},
	}
}

// Methods with side effects, the network or a running operation: called only to check they are wired with these arguments.
// Operation methods return at once and report through op:* events, so their result is null.
var wiredOnly = map[string][]any{
	"PackagesService.RefreshMetadata":                  nil,
	"PackagesService.GetPackages":                      {"rmppure", demoFirmware, "aarch64"},
	"PackagesService.GetPackageForOS":                  {"koreader", demoFirmware, "rmppure", "aarch64"},
	"PackagesService.GetPackageReleases":               {"koreader"},
	"PackagesService.GetReadmeContent":                 {""},
	"PackagesService.ToggleFavorite":                   {"koreader"},
	"PackagesService.ToggleFollow":                     {"koreader"},
	"PackagesService.SetPackageSeen":                   {"someone", "koreader", true},
	"PackagesService.CheckOSCompatibility":             {demoFirmware},
	"OSService.GetAvailableOSVersions":                 nil,
	"PackagesService.GetInstallChoices":                {[]string{"koreader"}, "rmppure"},
	"PackagesService.SimulateInstall":                  {[]string{"koreader"}, []string{}, "rmppure"},
	"PackagesService.SimulateUninstall":                {[]string{"koreader"}, []string{}, "rmppure"},
	"PackagesService.InstallPackages":                  {"op-install", []string{"koreader"}, []string{"koreader"}, "rmppure"},
	"PackagesService.UninstallPackages":                {"op-uninstall", []string{"koreader"}, "rmppure"},
	"PackagesService.GetUpgradeCandidates":             nil,
	"PackagesService.RunPackageUpgrade":                {"op-upgrade-one", []string{"koreader"}},
	"PackagesService.RunUpgrade":                       {"op-upgrade"},
	"PackagesService.RunMaintenanceCommand":            {"op-maint", "xovi-extensions", "start", "rmppure"},
	"PackagesService.RunSystemTask":                    {"op-task", "restart-xochitl", "rmppure"},
	"PackagesService.RunReenable":                      {"op-reenable"},
	"OperationsService.RespondToOperation":             {"op-none", "cancel"},
	"OperationsService.CancelOperation":                {"op-none"},
	"DeviceService.SaveDeviceTimezone":                 {"Europe/Stockholm"},
	"DeviceService.SetDeviceTimezone":                  {"op-tz", "Europe/Stockholm", "rmppure"},
	"ConfigService.RestartXochitl":                     {"op-restart"},
	"ConfigService.RescanLibrary":                      {"op-rescan"},
	"ConfigService.SetSleepScreen":                     {"op-sleep", "/home/root/sleep.png"},
	"ConfigService.ResetSleepScreen":                   {"op-sleep-reset"},
	"SystemService.UpdateSettings":                     {map[string]any{}},
	"ConnectionService.ResendConnectState":             nil,
	"PackagesService.GetInstalledPackagesWithVersions": nil, // also in readCases; listed so a removal from either is noticed
}

// Each allowed method has a case here, so a method added to the allowlist without a test fails this test.
func TestEveryAllowedMethodHasACase(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range readCases() {
		covered[c.method] = true
	}
	for name := range wiredOnly {
		covered[name] = true
	}
	for _, name := range appLoadMethods {
		if !covered[name] {
			t.Errorf("%s has no case in readCases or wiredOnly", name)
		}
	}
	for name := range covered {
		if !slices.Contains(appLoadMethods, name) {
			t.Errorf("%s has a case but is not allowed", name)
		}
	}
}

// The result of each call through AppLoad is the JSON the Wails binding gives the desktop frontend: json.Marshal of the method's value.
func TestResultsMatchTheDirectCall(t *testing.T) {
	b, s := newDemoBridge(t)
	for _, c := range readCases() {
		t.Run(c.method, func(t *testing.T) {
			res := call(t, b, c.method, c.args...)
			value, err := c.direct(s)
			if err != nil {
				if res.Error == nil || res.Error.Message != err.Error() || res.Error.Kind != application.RuntimeError {
					t.Errorf("bridge %+v, direct error %v", res, err)
				}
				return
			}
			want, _ := json.Marshal(value)
			if res.Error != nil || string(res.Result) != string(want) {
				t.Errorf("bridge result %s (error %+v)\n want %s", res.Result, res.Error, want)
			}
			if res.ID != 7 {
				t.Errorf("id %d", res.ID)
			}
		})
	}
}

func TestWiredMethodsAcceptTheirArguments(t *testing.T) {
	b, _ := newDemoBridge(t)
	for method, args := range wiredOnly {
		t.Run(method, func(t *testing.T) {
			res := call(t, b, method, args...)
			if res.Error != nil && res.Error.Kind == application.TypeError {
				t.Errorf("arguments refused: %s", res.Error.Message)
			}
		})
	}
}

// Errors come back as Wails' CallError: a TypeError for a wrong argument count or type, as the desktop frontend sees.
func TestErrorsUseTheCallErrorShape(t *testing.T) {
	b, _ := newDemoBridge(t)
	res := call(t, b, "DeviceService.GetDeviceArchitecture")
	if res.Error == nil || res.Error.Kind != application.TypeError || !strings.Contains(res.Error.Message, "expects 1 arguments, got 0") {
		t.Errorf("missing argument: %+v", res.Error)
	}
	res = call(t, b, "DeviceService.GetDeviceArchitecture", 42)
	if res.Error == nil || res.Error.Kind != application.TypeError || !strings.Contains(res.Error.Message, "could not parse argument #0") {
		t.Errorf("wrong type: %+v", res.Error)
	}
	data, _ := json.Marshal(res)
	var shape map[string]any
	json.Unmarshal(data, &shape)
	if _, ok := shape["result"]; ok {
		t.Errorf("an error result also carries a result: %s", data)
	}
	if e, _ := shape["error"].(map[string]any); e["message"] == nil || e["kind"] != "TypeError" {
		t.Errorf("error JSON %s", data)
	}
}

func TestVoidResultIsNull(t *testing.T) {
	b, _ := newDemoBridge(t)
	res := call(t, b, "OperationsService.CancelOperation", "op-none")
	if res.Error != nil || string(res.Result) != "null" {
		t.Errorf("result %s, error %+v", res.Result, res.Error)
	}
}

// End to end over a packet socket, as AppLoad delivers: a frontend attaching, a call, an operation and its events, then terminate.
func TestBridgeOverASocket(t *testing.T) {
	b, _ := newDemoBridge(t)
	sotype := unix.SOCK_DGRAM
	if runtime.GOOS == "linux" {
		sotype = unix.SOCK_SEQPACKET
	}
	backendEnd, apploadEnd, err := appload.SocketPair(sotype)
	if err != nil {
		t.Fatal(err)
	}
	defer backendEnd.Close()
	defer apploadEnd.Close()
	frontend := appload.NewConn(apploadEnd)
	served := make(chan error, 1)
	go func() {
		terminated, err := b.serve(appload.NewConn(backendEnd))
		if err == nil && !terminated {
			err = errors.New("serve ended without terminate")
		}
		served <- err
	}()

	messages := make(chan appload.Message, 64)
	go func() {
		for {
			msg, err := frontend.Read()
			if err != nil {
				close(messages)
				return
			}
			messages <- msg
		}
	}()
	next := func(match func(appload.Message) bool) appload.Message {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for {
			select {
			case msg, ok := <-messages:
				if !ok {
					t.Fatal("the backend closed the connection")
				}
				t.Logf("received type %d: %.200s", msg.Type, msg.Contents)
				if match(msg) {
					return msg
				}
			case <-deadline:
				t.Fatal("no matching message within 10 s")
			}
		}
	}
	event := func(name string) func(appload.Message) bool {
		return func(m appload.Message) bool {
			var e struct{ Name string }
			return m.Type == msgEvent && json.Unmarshal([]byte(m.Contents), &e) == nil && e.Name == name
		}
	}

	frontend.Write(appload.Message{Type: appload.TypeNewCoordinator, Contents: "1"})
	hello := next(event(eventBackendHello))
	if !strings.Contains(hello.Contents, `"frontends":1`) || !strings.Contains(hello.Contents, `"version":"`+version+`"`) {
		t.Errorf("hello %s", hello.Contents)
	}

	frontend.Write(appload.Message{Type: msgCall, Contents: `{"id":41,"method":"DeviceService.GetDeviceArchitecture","args":["rmppure"]}`})
	res := next(func(m appload.Message) bool { return m.Type == msgResult })
	if res.Contents != `{"id":41,"result":"aarch64"}` {
		t.Errorf("result %s", res.Contents)
	}

	frontend.Write(appload.Message{Type: msgCall, Contents: `{"id":42,"method":"ConfigService.RestartXochitl","args":["op-e2e"]}`})
	// Operations other tests started may still report here, so wait for this one's.
	done := next(func(m appload.Message) bool {
		return event("op:done")(m) && strings.Contains(m.Contents, `"id":"op-e2e"`)
	})
	if !strings.Contains(done.Contents, `"ok":true`) {
		t.Errorf("op:done %s", done.Contents)
	}

	frontend.Write(appload.Message{Type: appload.TypeTerminate, Contents: "close"})
	select {
	case err := <-served:
		if err != nil {
			t.Errorf("serve after terminate: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve kept running after terminate")
	}
}

func TestBadCallJSONIsIgnored(t *testing.T) {
	b, _ := newDemoBridge(t)
	backendEnd, apploadEnd, err := appload.SocketPair(unix.SOCK_DGRAM)
	if err != nil {
		t.Fatal(err)
	}
	defer backendEnd.Close()
	defer apploadEnd.Close()
	frontend := appload.NewConn(apploadEnd)
	served := make(chan error, 1)
	go func() {
		_, err := b.serve(appload.NewConn(backendEnd))
		served <- err
	}()
	frontend.Write(appload.Message{Type: msgCall, Contents: `{not json`})
	frontend.Write(appload.Message{Type: 99, Contents: `unknown`})
	frontend.Write(appload.Message{Type: appload.TypeTerminate, Contents: "close"})
	select {
	case err := <-served:
		if err != nil {
			t.Errorf("serve: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve stopped handling messages after a bad one")
	}
}

// attach connects a fake relay to the bridge and returns the frontend's end and a channel of what it receives.
func attach(t *testing.T, b *appLoadBridge) (*appload.Conn, <-chan appload.Message, <-chan bool) {
	t.Helper()
	backendEnd, apploadEnd, err := appload.SocketPair(unix.SOCK_DGRAM)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { backendEnd.Close(); apploadEnd.Close() })
	frontend := appload.NewConn(apploadEnd)
	terminated := make(chan bool, 1)
	b.mu.Lock()
	before := len(b.conns)
	b.mu.Unlock()
	go func() {
		term, _ := b.serve(appload.NewConn(backendEnd))
		terminated <- term
	}()
	// Registered before returning, so what the test sends next reaches this connection.
	deadline := time.Now().Add(5 * time.Second)
	for {
		b.mu.Lock()
		registered := len(b.conns) > before
		b.mu.Unlock()
		if registered {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the connection never registered")
		}
		time.Sleep(5 * time.Millisecond)
	}
	messages := make(chan appload.Message, 256)
	go func() {
		for {
			msg, err := frontend.Read()
			if err != nil {
				return
			}
			messages <- msg
		}
	}()
	return frontend, messages, terminated
}

func waitFor(t *testing.T, messages <-chan appload.Message, what string, match func(appload.Message) bool) appload.Message {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case msg := <-messages:
			if match(msg) {
				return msg
			}
		case <-deadline:
			t.Fatalf("no %s within 10 s", what)
		}
	}
}

func isEvent(name, id string) func(appload.Message) bool {
	return func(m appload.Message) bool {
		var e struct {
			Name string
			Data struct{ ID string }
		}
		return m.Type == msgEvent && json.Unmarshal([]byte(m.Contents), &e) == nil && e.Name == name && (id == "" || e.Data.ID == id)
	}
}

func isResult(id int64) func(appload.Message) bool {
	return func(m appload.Message) bool {
		var r struct{ ID int64 }
		return m.Type == msgResult && json.Unmarshal([]byte(m.Contents), &r) == nil && r.ID == id
	}
}

// Two relays at once (an old AppLoad session not yet gone, a new one starting): events reach both, a result only its caller.
func TestEventsReachEveryRelayAndResultsOnlyTheCaller(t *testing.T) {
	b, _ := newDemoBridge(t)
	first, firstMessages, _ := attach(t, b)
	_, secondMessages, _ := attach(t, b)
	time.Sleep(100 * time.Millisecond) // both registered before the call

	first.Write(appload.Message{Type: msgCall, Contents: `{"id":5,"method":"ConfigService.RestartXochitl","args":["op-both"]}`})
	waitFor(t, firstMessages, "the result on the caller", isResult(5))
	waitFor(t, firstMessages, "op:done on the first relay", isEvent("op:done", "op-both"))
	waitFor(t, secondMessages, "op:done on the second relay", isEvent("op:done", "op-both"))
	select {
	case msg := <-drain(secondMessages, isResult(5)):
		t.Errorf("the other relay got the result: %s", msg.Contents)
	case <-time.After(300 * time.Millisecond):
	}
}

func drain(messages <-chan appload.Message, match func(appload.Message) bool) <-chan appload.Message {
	found := make(chan appload.Message, 1)
	go func() {
		for msg := range messages {
			if match(msg) {
				found <- msg
				return
			}
		}
	}()
	return found
}

func TestServeReportsTerminateApartFromADroppedConnection(t *testing.T) {
	b, _ := newDemoBridge(t)
	frontend, _, terminated := attach(t, b)
	frontend.Write(appload.Message{Type: appload.TypeTerminate, Contents: "close"})
	select {
	case term := <-terminated:
		if !term {
			t.Error("terminate was reported as a dropped connection")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not end on terminate")
	}
}

func callBackend(t *testing.T, b *appLoadBridge, method string) json.RawMessage {
	t.Helper()
	res := b.call(callRequest{ID: 1, Method: method})
	if res.Error != nil {
		t.Fatalf("%s: %+v", method, res.Error)
	}
	return res.Result
}

// A frontend that attaches mid-operation (after a xochitl restart, or a "Close, keep installing") finds it in Backend.Status, and the
// result in Backend.LastOperation once it ends, from memory and, after a backend restart, from disk.
func TestOperationsAreTrackedAndTheLastOnePersists(t *testing.T) {
	b, _ := newDemoBridge(t)
	b.lastPath = filepath.Join(t.TempDir(), "appload-last-operation.json")

	if got := callBackend(t, b, "Backend.LastOperation"); string(got) != "null" {
		t.Fatalf("LastOperation before any = %s", got)
	}
	frontend, messages, _ := attach(t, b)
	// A frontend is attached, so the prompt below waits for it rather than getting the backend's default answer.
	frontend.Write(appload.Message{Type: appload.TypeNewCoordinator, Contents: "1"})
	waitFor(t, messages, "hello", isEvent(eventBackendHello, ""))

	// Tracked from the call, before its events: a prompt keeps it running until it is answered.
	b.trackStart(callRequest{Method: "PackagesService.InstallPackages", Args: []json.RawMessage{json.RawMessage(`"op-track"`), json.RawMessage(`["koreader"]`)}})
	b.DispatchWailsEvent(&application.CustomEvent{Name: eventOperationOutput, Data: OperationOutput{ID: "op-track", Text: "Installing koreader\n"}})
	b.DispatchWailsEvent(&application.CustomEvent{Name: eventOperationPrompt, Data: map[string]any{"id": "op-track", "title": "Build hashtable"}})
	var status backendStatus
	json.Unmarshal(callBackend(t, b, "Backend.Status"), &status)
	if len(status.Operations) != 1 {
		t.Fatalf("status %+v", status)
	}
	op := status.Operations[0]
	if op.ID != "op-track" || op.Method != "PackagesService.InstallPackages" || !strings.Contains(op.Output, "Installing koreader") || !strings.Contains(string(op.Prompt), "Build hashtable") {
		t.Errorf("running operation %+v", op)
	}
	if status.Frontends != 1 {
		t.Errorf("frontends %d, want 1", status.Frontends)
	}
	frontend.Write(appload.Message{Type: appload.TypeNewCoordinator, Contents: "2"})
	hello := waitFor(t, messages, "hello", isEvent(eventBackendHello, ""))
	if !strings.Contains(hello.Contents, `"operations":1`) {
		t.Errorf("hello %s does not tell the frontend an operation runs", hello.Contents)
	}

	b.clearPrompt(json.RawMessage(`"op-track"`))
	b.DispatchWailsEvent(&application.CustomEvent{Name: eventOperationDone, Data: OperationResult{ID: "op-track", OK: true}})
	json.Unmarshal(callBackend(t, b, "Backend.Status"), &status)
	if len(status.Operations) != 0 {
		t.Errorf("still running after op:done: %+v", status.Operations)
	}
	var last trackedOperation
	json.Unmarshal(callBackend(t, b, "Backend.LastOperation"), &last)
	if last.ID != "op-track" || last.FinishedAt == nil || !strings.Contains(string(last.Result), `"ok":true`) || last.Prompt != nil {
		t.Errorf("last operation %+v", last)
	}

	// A new backend, as after the daemon itself restarted, reads it from disk.
	reloaded := newAppLoadBridge(context.Background(), filepath.Dir(b.lastPath))
	var fromDisk trackedOperation
	json.Unmarshal(callBackend(t, reloaded, "Backend.LastOperation"), &fromDisk)
	if fromDisk.ID != "op-track" || !strings.Contains(string(fromDisk.Result), `"ok":true`) {
		t.Errorf("from disk %+v", fromDisk)
	}

	callBackend(t, b, "Backend.ClearLastOperation")
	if got := callBackend(t, b, "Backend.LastOperation"); string(got) != "null" {
		t.Errorf("after clear = %s", got)
	}
	if _, err := os.Stat(b.lastPath); !os.IsNotExist(err) {
		t.Errorf("the file survived the clear: %v", err)
	}
}

func TestTrackedOutputKeepsTheTail(t *testing.T) {
	b, _ := newDemoBridge(t)
	b.trackStart(callRequest{Method: "PackagesService.RunUpgrade", Args: []json.RawMessage{json.RawMessage(`"op-long"`)}})
	for i := 0; i < 2000; i++ {
		b.observe(&application.CustomEvent{Name: eventOperationOutput, Data: OperationOutput{ID: "op-long", Text: fmt.Sprintf("line %04d of output\n", i)}})
	}
	b.mu.Lock()
	out := b.running["op-long"].Output
	b.mu.Unlock()
	if len(out) > maxTrackedOutput || !strings.HasSuffix(out, "line 1999 of output\n") {
		t.Errorf("kept %d bytes ending %q", len(out), out[len(out)-30:])
	}
}

func TestAnOperationRefusedAtTheCallIsNotTracked(t *testing.T) {
	b, _ := newDemoBridge(t)
	res := call(t, b, "ConfigService.RestartXochitl", "op-bad", "extra")
	if res.Error == nil {
		t.Fatal("a call with an extra argument went through")
	}
	if n := b.operationsRunning(); n != 0 {
		t.Errorf("%d operations tracked after a refused call", n)
	}
}

func TestIdleNeedsNoFrontendNoOperationAndTime(t *testing.T) {
	b, _ := newDemoBridge(t)
	if b.idleFor(time.Hour) {
		t.Error("idle for an hour right after start")
	}
	b.mu.Lock()
	b.lastActive = time.Now().Add(-2 * time.Hour)
	b.mu.Unlock()
	if !b.idleFor(time.Hour) {
		t.Error("not idle after two quiet hours")
	}
	b.trackStart(callRequest{Method: "PackagesService.RunUpgrade", Args: []json.RawMessage{json.RawMessage(`"op-idle"`)}})
	b.mu.Lock()
	b.lastActive = time.Now().Add(-2 * time.Hour)
	b.mu.Unlock()
	if b.idleFor(time.Hour) {
		t.Error("idle while an operation runs")
	}
}

func TestBackendMethodsAreNotServiceMethods(t *testing.T) {
	for _, name := range backendMethods {
		if slices.Contains(appLoadMethods, name) {
			t.Errorf("%s is in both lists", name)
		}
	}
	for name := range operationMethods {
		if !slices.Contains(appLoadMethods, name) {
			t.Errorf("operation method %s is not allowed", name)
		}
	}
}

// Output that arrives after an operation's op:done must not start tracking it again: the daemon would wait for it forever and never
// exit (seen on the Paper Pro after an install: "the frontend closed while 1 operations run").
func TestLateOutputDoesNotResurrectAFinishedOperation(t *testing.T) {
	b, _ := newDemoBridge(t)
	b.trackStart(callRequest{Method: "PackagesService.InstallPackages", Args: []json.RawMessage{json.RawMessage(`"op-install"`)}})
	b.observe(&application.CustomEvent{Name: eventOperationDone, Data: map[string]any{"id": "op-install", "ok": true}})
	b.observe(&application.CustomEvent{Name: eventOperationOutput, Data: OperationOutput{ID: "op-install", Text: "late line\n"}})
	if n := b.operationsRunning(); n != 0 {
		t.Fatalf("%d operations running after op:done and late output, want 0", n)
	}
}
