//go:build integration

package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Records the commands each v1 flow of the on-device port sends to the tablet, as the reference for what the AppLoad backend must do (docs/port/flows).
// Opt in with REMANAGER_PORT_FLOWS=<dir>; each flow writes <dir>/<flow>.log.

type flowRecorder struct {
	t      *testing.T
	tablet *fakeTablet
	dir    string
	flow   string
	out    strings.Builder
}

func newFlowRecorder(t *testing.T, tablet *fakeTablet, flow string) *flowRecorder {
	t.Helper()
	dir := os.Getenv("REMANAGER_PORT_FLOWS")
	if dir == "" {
		t.Skip("set REMANAGER_PORT_FLOWS to a directory to record the port's flow logs")
	}
	r := &flowRecorder{t: t, tablet: tablet, dir: dir, flow: flow}
	fmt.Fprintf(&r.out, "# Flow: %s\n# Recorded against scripts/fake-remarkable (Paper Pro, OS %s) by %s.\n", flow, tablet.osVersion(), t.Name())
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
	if err := os.MkdirAll(r.dir, 0o755); err != nil {
		r.t.Errorf("flow dir: %v", err)
		return
	}
	path := filepath.Join(r.dir, r.flow+".log")
	if err := os.WriteFile(path, []byte(r.out.String()), 0o644); err != nil {
		r.t.Errorf("write %s: %v", path, err)
	}
}

func TestPortFlowConnectAndDevice(t *testing.T) {
	requireDocker(t)
	tablet := startFakeTablet(t, fakeTabletOptions{})
	rec := newFlowRecorder(t, tablet, "01-connect-and-device")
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

func TestPortFlowConfig(t *testing.T) {
	requireDocker(t)
	tablet := startFakeTablet(t, fakeTabletOptions{})
	app := connectApp(t, tablet)
	rec := newFlowRecorder(t, tablet, "02-config")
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

func TestPortFlowMods(t *testing.T) {
	requireDocker(t)
	tablet, app := vellumTablet(t)
	rec := newFlowRecorder(t, tablet, "03-mods")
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

func TestPortFlowCancel(t *testing.T) {
	requireDocker(t)
	tablet := startFakeTablet(t, fakeTabletOptions{stepSeconds: 2})
	app := connectApp(t, tablet)
	modsProxyMode(t, app, false)
	rec := newFlowRecorder(t, tablet, "04-cancel")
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
