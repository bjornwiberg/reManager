//go:build integration

package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// Runs each v1 flow of the on-device port against the fake tablet over two transports:
//   - sshd: the tablet's own sshd, as desktop and mobile reManager connect today.
//   - localssh: internal/localssh running inside the fake tablet, as the on-device backend will (M1 acceptance).
// With REMANAGER_PORT_FLOWS=<dir>, each flow also writes the commands the tablet received to <dir>/<flow>.log (sshd) and <dir>/localssh/<flow>.log,
// the reference for what the AppLoad backend must do (docs/port/flows).

const (
	transportSSHD     = "sshd"
	transportLocalSSH = "localssh"
)

var portTransports = []string{transportSSHD, transportLocalSSH}

func forEachTransport(t *testing.T, run func(t *testing.T, transport string)) {
	requireDocker(t)
	for _, transport := range portTransports {
		t.Run(transport, func(t *testing.T) { run(t, transport) })
	}
}

func portTablet(t *testing.T, opts fakeTabletOptions, transport string) *fakeTablet {
	t.Helper()
	tablet := startFakeTablet(t, opts)
	if transport == transportLocalSSH {
		useLocalSSH(t, tablet)
	}
	return tablet
}

// portVellumTablet is vellumTablet over either transport.
func portVellumTablet(t *testing.T, transport string) (*fakeTablet, *testApp) {
	t.Helper()
	tablet := portTablet(t, fakeTabletOptions{realVellum: true, osVersion: currentOSVersion, hashtabSeconds: 1}, transport)
	from := emitted.mark()
	app := connectApp(t, tablet)
	emitted.waitFor(t, from, time.Minute, "vellum:missing")
	t.Setenv("VELLUM_BOOTSTRAP_DIR", cachedBootstrapFiles(t))
	if run := runOp(t, app, 5*time.Minute, nil, func(id string) { app.BootstrapVellum(id) }); !run.result.OK {
		t.Fatalf("bootstrap: %+v; output:\n%s", run.result, run.output)
	}
	waitForCatalog(t, app)
	return tablet, app
}

var localSSHHelper struct {
	once sync.Once
	path string
	err  error
}

// buildLocalSSHHelper cross-compiles localssh-stdio for the fake tablet, which runs Linux on the host's architecture.
func buildLocalSSHHelper(t *testing.T) string {
	t.Helper()
	localSSHHelper.once.Do(func() {
		dir, err := os.MkdirTemp("", "localssh-stdio")
		if err != nil {
			localSSHHelper.err = err
			return
		}
		localSSHHelper.path = filepath.Join(dir, "localssh-stdio")
		build := exec.Command("go", "build", "-o", localSSHHelper.path, "./internal/localssh/cmd/localssh-stdio")
		build.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+runtime.GOARCH, "CGO_ENABLED=0")
		if out, err := build.CombinedOutput(); err != nil {
			localSSHHelper.err = fmt.Errorf("%v: %s", err, out)
		}
	})
	if localSSHHelper.err != nil {
		t.Fatalf("build localssh-stdio: %v", localSSHHelper.err)
	}
	return localSSHHelper.path
}

// useLocalSSH points the tablet's address at a local port where each connection runs localssh-stdio inside the tablet, in place of its sshd.
// The environment and directory match what the tablet's sshd gives root, and requests go to the same command log.
func useLocalSSH(t *testing.T, tablet *fakeTablet) {
	t.Helper()
	data, err := os.ReadFile(buildLocalSSHHelper(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tablet.dir, "localssh-stdio"), data, 0o755); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			cmd := exec.Command("docker", "exec", "-i", "-w", "/home/root",
				"-e", "HOME=/home/root", "-e", "USER=root", "-e", "LOCALSSH_LOG=/var/log/remanager-commands.log",
				tablet.container, "/fake/localssh-stdio")
			cmd.Stdout = conn
			stdin, err := cmd.StdinPipe()
			if err == nil {
				err = cmd.Start()
			}
			if err != nil {
				conn.Close()
				continue
			}
			go func() {
				io.Copy(stdin, conn)
				stdin.Close()
			}()
			go func() {
				cmd.Wait()
				conn.Close()
			}()
		}
	}()
	tablet.addr = listener.Addr().String()
}

type flowRecorder struct {
	t      *testing.T
	tablet *fakeTablet
	path   string
	out    strings.Builder
}

func newFlowRecorder(t *testing.T, tablet *fakeTablet, flow, transport string) *flowRecorder {
	t.Helper()
	r := &flowRecorder{t: t, tablet: tablet}
	if dir := os.Getenv("REMANAGER_PORT_FLOWS"); dir != "" {
		if transport != transportSSHD {
			dir = filepath.Join(dir, transport)
		}
		r.path = filepath.Join(dir, flow+".log")
	}
	fmt.Fprintf(&r.out, "# Flow: %s\n# Recorded against scripts/fake-remarkable (Paper Pro, OS %s) over %s by %s.\n", flow, tablet.osVersion(), transport, t.Name())
	fmt.Fprintf(&r.out, "# Each step lists the service calls made, then every command the tablet received, in order.\n")
	fmt.Fprintf(&r.out, "# The timestamp column of the fake tablet's log is dropped so re-recording gives a stable diff.\n")
	t.Cleanup(r.write)
	return r
}

func (f *fakeTablet) osVersion() string {
	return strings.TrimSpace(f.run(`sed -n 's/^RELEASE_VERSION=//p' /usr/share/remarkable/update.conf`))
}

// step clears the tablet's command log, runs the calls, and appends what the tablet received.
func (r *flowRecorder) step(name string, calls string, run func()) {
	r.t.Helper()
	r.tablet.run(": > /var/log/remanager-commands.log")
	run()
	// Commands still in flight when run returns land a moment later.
	time.Sleep(500 * time.Millisecond)
	fmt.Fprintf(&r.out, "\n## %s\n# calls: %s\n", name, calls)
	for _, line := range strings.Split(strings.TrimRight(r.tablet.commands(), "\n"), "\n") {
		if line == "" {
			continue
		}
		if _, command, ok := strings.Cut(line, "\t"); ok {
			line = command
		}
		r.out.WriteString(line + "\n")
	}
}

func (r *flowRecorder) write() {
	if r.path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(r.path), 0o755); err != nil {
		r.t.Errorf("flow dir: %v", err)
		return
	}
	if err := os.WriteFile(r.path, []byte(r.out.String()), 0o644); err != nil {
		r.t.Errorf("write %s: %v", r.path, err)
	}
}

func TestPortFlowConnectAndDevice(t *testing.T) { forEachTransport(t, portFlowConnectAndDevice) }

func portFlowConnectAndDevice(t *testing.T, transport string) {
	tablet := portTablet(t, fakeTabletOptions{}, transport)
	rec := newFlowRecorder(t, tablet, "01-connect-and-device", transport)
	var app *testApp
	rec.step("connect", "Connect (replaced by LocalExecutor on the tablet; kept to show the probes reManager runs at start)", func() {
		app = connectSavedDevice(t, tablet)
	})
	rec.step("device info", "DeviceService.GetDeviceInfo, GetDeviceArchitecture", func() {
		app.GetDeviceInfo()
		app.GetDeviceArchitecture(paperPro)
	})
	rec.step("xochitl status", "DeviceService.GetXochitlStatus, GetXochitlStatusQuick", func() {
		app.GetXochitlStatus()
		app.GetXochitlStatusQuick()
	})
	rec.step("os update status", "DeviceService.GetUpdateServiceStatus", func() {
		app.GetUpdateServiceStatus()
	})
	rec.step("timezone status", "DeviceService.GetTimezoneStatus", func() {
		app.SaveDeviceTimezone("Europe/Stockholm")
		app.GetTimezoneStatus()
	})
	rec.step("set timezone", "DeviceService.SetDeviceTimezone", func() {
		requireOperationOK(t, "set timezone", runOp(t, app, time.Minute, nil, func(id string) {
			app.SetDeviceTimezone(id, "Europe/Stockholm", paperPro)
		}))
	})
}

func TestPortFlowConfig(t *testing.T) { forEachTransport(t, portFlowConfig) }

func portFlowConfig(t *testing.T, transport string) {
	tablet := portTablet(t, fakeTabletOptions{}, transport)
	app := connectApp(t, tablet)
	rec := newFlowRecorder(t, tablet, "02-config", transport)
	rec.step("disable automatic os updates", "PackagesService.RunSystemTask(disable-updates)", func() {
		requireOperationOK(t, "disable updates", runSystemTask(t, app, "disable-updates"))
	})
	rec.step("enable automatic os updates", "PackagesService.RunSystemTask(enable-updates)", func() {
		requireOperationOK(t, "enable updates", runSystemTask(t, app, "enable-updates"))
	})
	rec.step("restart the interface", "ConfigService.RestartXochitl", func() {
		if _, err := runQuietOp(t, app, time.Minute, func(id string) { app.RestartXochitl(id) }); err != nil {
			t.Fatalf("RestartXochitl: %v", err)
		}
	})
	// The fake tablet runs no librarian mod, so the rescan ends in an error; the commands it sends are what matters here.
	var rescanErr error
	rec.step("rescan the library (no librarian on the fake tablet, so it reports an error)", "ConfigService.RescanLibrary", func() {
		_, rescanErr = runQuietOp(t, app, time.Minute, func(id string) { app.RescanLibrary(id) })
	})
	fmt.Fprintf(&rec.out, "# RescanLibrary returned: %v\n", rescanErr)

	// docker cp fails once reManager has remounted the root read-only, so the picture goes through exec into /home, which stays writable.
	var picture bytes.Buffer
	png.Encode(&picture, image.NewGray(image.Rect(0, 0, 16, 16)))
	tablet.run("echo " + base64.StdEncoding.EncodeToString(picture.Bytes()) + " | base64 -d > /home/root/sleep.png")
	rec.step("sleep screen status", "ConfigService.IsSleepScreenSupported, GetSleepScreen", func() {
		app.IsSleepScreenSupported()
		app.GetSleepScreen()
	})
	rec.step("set sleep screen", "ConfigService.SetSleepScreen (the image is already on the tablet; the desktop app uploads it over SFTP first)", func() {
		if _, err := runQuietOp(t, app, time.Minute, func(id string) { app.SetSleepScreen(id, "/home/root/sleep.png") }); err != nil {
			t.Fatalf("SetSleepScreen: %v", err)
		}
	})
	rec.step("reset sleep screen", "ConfigService.ResetSleepScreen", func() {
		if _, err := runQuietOp(t, app, time.Minute, func(id string) { app.ResetSleepScreen(id) }); err != nil {
			t.Fatalf("ResetSleepScreen: %v", err)
		}
	})
}

func TestPortFlowMods(t *testing.T) { forEachTransport(t, portFlowMods) }

func portFlowMods(t *testing.T, transport string) {
	tablet, app := portVellumTablet(t, transport)
	rec := newFlowRecorder(t, tablet, "03-mods", transport)
	small := modsSmallMod(t, app)
	hashtable := modsHashtableMod(t, app)
	upgradable, older := modsUpgradableMod(t, app)

	rec.step("list and search", "PackagesService.RefreshMetadata, GetPackages, GetInstalledPackagesWithOsCheck, GetPackageCompatibilityStatus", func() {
		app.RefreshMetadata()
		waitForCatalog(t, app)
		app.GetPackages(paperPro, currentOSVersion, "aarch64")
		app.GetInstalledPackagesWithOsCheck()
		app.GetPackageCompatibilityStatus()
	})
	rec.step("details", "PackagesService.GetPackageForOS, GetPackageReleases, GetReadmeContent", func() {
		if pkg := app.GetPackageForOS(hashtable, currentOSVersion, paperPro, "aarch64"); pkg != nil && pkg.ReadmeURL != nil {
			app.GetReadmeContent(*pkg.ReadmeURL)
		}
		app.GetPackageReleases(hashtable)
	})
	rec.step("favorites and follows", "PackagesService.ToggleFavorite, GetFavorites, ToggleFollow, GetFollows", func() {
		app.ToggleFavorite(small)
		app.GetFavorites()
		app.ToggleFollow(small)
		app.GetFollows()
	})
	rec.step("simulate install", "PackagesService.GetInstallChoices, GetPackageConflicts, SimulateInstall", func() {
		app.GetInstallChoices([]string{hashtable, small}, paperPro)
		installed, _ := app.GetInstalledPackagesWithVersions()
		app.GetPackageConflicts(installed, []string{hashtable, small}, paperPro, currentOSVersion)
		if sim, err := app.SimulateInstall([]string{hashtable, small}, nil, paperPro); err != nil || sim.Error != "" {
			t.Fatalf("SimulateInstall = %+v, %v", sim, err)
		}
	})
	rec.step("install (with hashtable rebuild and xochitl start prompt)", "PackagesService.InstallPackages; OperationsService.RespondToOperation", func() {
		sim, _ := app.SimulateInstall([]string{hashtable, small}, nil, paperPro)
		run := runOp(t, app, 3*time.Minute, modsAnswerHashtable("Start with mods"), func(id string) {
			app.InstallPackages(id, []string{hashtable, small}, sim.Packages, paperPro)
		})
		requireOperationOK(t, "install", run)
	})
	rec.step("simulate uninstall", "PackagesService.SimulateUninstall", func() {
		app.SimulateUninstall([]string{small}, nil, paperPro)
	})
	rec.step("uninstall", "PackagesService.UninstallPackages", func() {
		requireOperationOK(t, "uninstall", runOp(t, app, 2*time.Minute, nil, func(id string) {
			app.UninstallPackages(id, []string{small}, paperPro)
		}))
	})

	modsInstallOlder(t, tablet, app, upgradable, older)
	app.vellumClient.InvalidateInstalledCache()
	rec.step("upgrade candidates", "PackagesService.GetUpgradeCandidates", func() {
		if candidates, err := app.GetUpgradeCandidates(); err != nil || candidates[upgradable].From != older {
			t.Fatalf("GetUpgradeCandidates = %v, %v; want %s from %s", candidates, err, upgradable, older)
		}
	})
	rec.step("upgrade one", "PackagesService.RunPackageUpgrade", func() {
		requireOperationOK(t, "upgrade one", runOp(t, app, 2*time.Minute, modsAnswerHashtable("Start with mods"), func(id string) {
			app.RunPackageUpgrade(id, []string{upgradable})
		}))
	})
	rec.step("upgrade all", "PackagesService.RunUpgrade", func() {
		requireOperationOK(t, "upgrade all", runOp(t, app, 3*time.Minute, modsAnswerHashtable("Start with mods"), func(id string) {
			app.RunUpgrade(id)
		}))
	})
	rec.step("maintenance commands", "PackagesService.GetAllMaintenanceCommands, GetSystemTasksInfo, RunMaintenanceCommand(xovi-extensions, start)", func() {
		app.GetAllMaintenanceCommands()
		app.GetSystemTasksInfo()
		requireOperationOK(t, "start with mods", runMaintenanceCommand(t, app, "xovi-extensions", "start", nil))
	})
}

func TestPortFlowCancel(t *testing.T) { forEachTransport(t, portFlowCancel) }

func portFlowCancel(t *testing.T, transport string) {
	tablet := portTablet(t, fakeTabletOptions{stepSeconds: 2}, transport)
	app := connectApp(t, tablet)
	modsProxyMode(t, app, false)
	rec := newFlowRecorder(t, tablet, "04-cancel", transport)
	packages := []string{"stop-one", "stop-two", "stop-three"}
	rec.step("install, then cancel during the second mod", "PackagesService.InstallPackages; OperationsService.CancelOperation", func() {
		run := runOp(t, app, time.Minute, nil, func(id string) {
			app.InstallPackages(id, packages, packages, paperPro)
			go func() {
				deadline := time.Now().Add(30 * time.Second)
				for time.Now().Before(deadline) {
					for _, p := range modsProgress(id) {
						if p.Component == packages[1] {
							app.CancelOperation(id)
							return
						}
					}
					time.Sleep(50 * time.Millisecond)
				}
			}()
		})
		if !run.result.Canceled {
			t.Errorf("result %+v, want canceled", run.result)
		}
	})
}
