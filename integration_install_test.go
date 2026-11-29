//go:build integration

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// M5b: installing the on-device app on a tablet without Vellum, and getting it back after an OS update (docs/port/INSTALL.md). The
// package is built as for release (scripts/remarkable/package.sh, build-apk.sh) and installed with the real Vellum; then the installed
// backend is started as AppLoad would start it.

// AppLoad needs remarkable-os >= 3.28 and < 3.30, so the fake tablet runs a 3.29 OS for these tests.
const installTestOS = "3.29.0.68"

const appDir = "/home/root/xovi/exthome/appload/remanager"

var portPackage struct {
	once sync.Once
	apk  string
	err  error
}

func buildPortPackage(t *testing.T) string {
	t.Helper()
	if runtime.GOARCH != "arm64" {
		t.Skip("the package is for aarch64 and the fake tablet runs the host's architecture")
	}
	portPackage.once.Do(func() {
		dir, err := os.MkdirTemp("", "remanager-port-package")
		if err != nil {
			portPackage.err = err
			return
		}
		for _, script := range [][]string{{"scripts/remarkable/package.sh", dir, "arm64"}, {"scripts/remarkable/build-apk.sh", dir}} {
			if out, err := exec.Command(script[0], script[1:]...).CombinedOutput(); err != nil {
				portPackage.err = fmt.Errorf("%s: %v: %s", script[0], err, out)
				return
			}
		}
		matches, _ := filepath.Glob(filepath.Join(dir, "remanager-appload-*-aarch64.apk"))
		if len(matches) != 1 {
			portPackage.err = fmt.Errorf("want one apk in %s, got %v", dir, matches)
			return
		}
		portPackage.apk = matches[0]
	})
	if portPackage.err != nil {
		t.Fatal(portPackage.err)
	}
	return portPackage.apk
}

func copyToTablet(t *testing.T, tablet *fakeTablet, src, name string) string {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tablet.dir, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return "/fake/" + name
}

// sideload installs the package as INSTALL.md says to until it is in the index.
func sideload(t *testing.T, tablet *fakeTablet) {
	t.Helper()
	apk := copyToTablet(t, tablet, buildPortPackage(t), "remanager-appload.apk")
	if os.Getenv("REMANAGER_DEBUG_SIDELOAD") != "" {
		t.Logf("diagnostics:\n%s", tablet.run("cat /home/root/.vellum/state/osver; echo; /home/root/.vellum/bin/vellum list appload 2>&1 | tail -5; /home/root/.vellum/bin/vellum list -I 2>&1 | head; /home/root/.vellum/bin/vellum add --simulate appload 2>&1 | tail -8; /home/root/.vellum/bin/vellum add --allow-untrusted --simulate "+apk+" 2>&1 | tail -12"))
	}
	tablet.run("/home/root/.vellum/bin/vellum add --allow-untrusted " + apk)
}

// requireWorkingApp checks the AppLoad app directory and that its backend answers when started as AppLoad starts it.
func requireWorkingApp(t *testing.T, tablet *fakeTablet) {
	t.Helper()
	for _, file := range []string{"manifest.json", "icon.png", "resources.rcc", "backend/entry"} {
		tablet.run("test -s " + appDir + "/" + file)
	}
	tablet.run("test -x " + appDir + "/backend/entry")
	var manifest map[string]any
	if err := json.Unmarshal([]byte(tablet.run("cat "+appDir+"/manifest.json")), &manifest); err != nil || manifest["loadsBackend"] != true || manifest["id"] != "remanager" {
		t.Fatalf("manifest %v %v", manifest, err)
	}
	installed := tablet.run("/home/root/.vellum/bin/vellum list -I")
	for _, pkg := range []string{"remanager-appload", "appload", "qt-resource-rebuilder", "xovi"} {
		if !strings.Contains(installed, pkg) {
			t.Errorf("%s is not installed:\n%s", pkg, installed)
		}
	}

	installPortBinaries(t, tablet) // appload-mock; the backend is the installed one
	f := startBackendWith(t, tablet, "cd "+appDir+" && exec /fake/appload-mock "+appDir+"/backend/entry")
	f.send(-2, "1")
	f.event(30*time.Second, portEventHello, nil)
	f.event(time.Minute, "vellum:ready", nil)
	if got := f.call(30*time.Second, "PackagesService.GetInstalledPackagesWithVersions"); !strings.Contains(string(got), `"remanager-appload"`) {
		t.Errorf("the installed backend does not see itself installed: %s", got)
	}
	f.stdin.Close()
	waitUntil(t, 20*time.Second, "the daemon exiting", func() bool {
		return strings.TrimSpace(tablet.run(`pgrep -f 'backend/entry --daemon$' || true`)) == ""
	})
}

// Path 2: SSH only. Vellum from its bootstrap script (offline files, checksums verified), then the package.
func TestPortInstallOverSSH(t *testing.T) {
	requireDocker(t)
	buildPortPackage(t)
	tablet := startFakeTablet(t, fakeTabletOptions{realVellum: true, osVersion: installTestOS})
	for _, name := range []string{"bootstrap.sh", "apk-aarch64", "vellum-linux-arm64", "packages.rsa.pub"} {
		copyToTablet(t, tablet, filepath.Join(cachedBootstrapFiles(t), name), "bootstrap-"+name)
	}
	tablet.run(`mkdir -p /tmp/vellum-offline && for f in apk-aarch64 vellum-linux-arm64 packages.rsa.pub; do cp /fake/bootstrap-$f /tmp/vellum-offline/$f; done
		sh /fake/bootstrap-bootstrap.sh --offline /tmp/vellum-offline`)
	sideload(t, tablet)
	requireWorkingApp(t, tablet)

	// Path 3: an OS update turns xovi off; vellum reenable puts it back, and the app with it.
	tablet.run("rm -f /etc/vellum/reenabled")
	if status := strings.TrimSpace(tablet.run("/home/root/.vellum/bin/vellum reenable status || true")); status != "needed" {
		t.Fatalf("reenable status after the simulated OS update: %q", status)
	}
	tablet.run("/home/root/.vellum/bin/vellum reenable")
	if status := strings.TrimSpace(tablet.run("/home/root/.vellum/bin/vellum reenable status || true")); status != "ok" {
		t.Fatalf("reenable status after vellum reenable: %q", status)
	}
	requireWorkingApp(t, tablet)
}

// Path 1: through desktop or mobile reManager, which installs Vellum itself (BootstrapVellum); then the package.
func TestPortInstallThroughDesktopReManager(t *testing.T) {
	requireDocker(t)
	buildPortPackage(t)
	tablet := startFakeTablet(t, fakeTabletOptions{realVellum: true, osVersion: installTestOS, hashtabSeconds: 1})
	from := emitted.mark()
	app := connectApp(t, tablet)
	emitted.waitFor(t, from, time.Minute, "vellum:missing")
	t.Setenv("VELLUM_BOOTSTRAP_DIR", cachedBootstrapFiles(t))
	if run := runOp(t, app, 5*time.Minute, nil, func(id string) { app.BootstrapVellum(id) }); !run.result.OK {
		t.Fatalf("bootstrap: %+v; output:\n%s", run.result, run.output)
	}
	// Until remanager-appload is in the index, Discover cannot offer it; the sideload stands in for adding it there.
	sideload(t, tablet)
	requireWorkingApp(t, tablet)
}
