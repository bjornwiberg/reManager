//go:build remarkable

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Records what the services answer in demo mode, through the bridge, as fixtures for the QML frontend's tests (remarkable/tests/fixtures),
// so its fake backend replays real responses. Opt in: REMANAGER_WRITE_QML_FIXTURES=remarkable/tests/fixtures/demo.json. Needs the network
// for the catalog. Re-record when a service's result type changes.
func TestWriteQMLFixtures(t *testing.T) {
	path := os.Getenv("REMANAGER_WRITE_QML_FIXTURES")
	if path == "" {
		t.Skip("set REMANAGER_WRITE_QML_FIXTURES to a file to record the QML fixtures")
	}
	b, s := newDemoBridge(t)
	deadline := time.Now().Add(time.Minute)
	for !s.packages.metadata.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("the catalog never loaded")
		}
		time.Sleep(100 * time.Millisecond)
	}
	device, firmware, arch := string(demoDeviceType), demoFirmware, demoArch

	record := map[string]json.RawMessage{}
	get := func(method string, args ...any) json.RawMessage {
		t.Helper()
		res := call(t, b, method, args...)
		if res.Error != nil {
			// Recorded as the error it is (some methods refuse demo mode), in the shape FakeBackend replays.
			data, _ := json.Marshal(map[string]any{"error": res.Error})
			record[method] = data
			return nil
		}
		record[method] = res.Result
		return res.Result
	}

	for _, method := range []string{
		"DeviceService.GetDeviceInfo", "DeviceService.GetXochitlStatus", "DeviceService.GetUpdateServiceStatus",
		"DeviceService.GetTimezoneStatus", "DeviceService.CheckHashtabVersion",
		"PackagesService.GetInstalledPackagesWithOsCheck", "PackagesService.GetInstalledPackagesWithVersions",
		"PackagesService.GetUpgradeCandidates", "PackagesService.GetFavorites", "PackagesService.GetFollows",
		"PackagesService.GetAllMaintenanceCommands", "PackagesService.GetSystemTasksInfo", "PackagesService.GetPackageCompatibilityStatus",
		"PackagesService.CatalogLoadFailed", "ConfigService.IsSleepScreenSupported", "ConfigService.GetSleepScreen",
		"SystemService.GetSettings", "SystemService.GetAppVersion", "ConnectionService.GetCurrentConnection",
		"OperationsService.PendingOperationPrompt",
	} {
		get(method)
	}
	get("DeviceService.GetDeviceArchitecture", device)

	// The catalog, cut to the installed mods and a slice of the rest, so the fixture stays small.
	var packages []map[string]any
	json.Unmarshal(get("PackagesService.GetPackages", device, firmware, arch), &packages)
	var installed map[string]string
	json.Unmarshal(record["PackagesService.GetInstalledPackagesWithVersions"], &installed)
	var kept []map[string]any
	for i, pkg := range packages {
		name, _ := pkg["name"].(string)
		if _, ok := installed[name]; ok || i%6 == 0 {
			kept = append(kept, pkg)
		}
	}
	data, _ := json.Marshal(kept)
	record["PackagesService.GetPackages"] = data

	if len(kept) > 0 {
		name, _ := kept[0]["name"].(string)
		get("PackagesService.GetPackageReleases", name)
		get("PackagesService.SimulateInstall", []string{name}, []string{}, device)
		get("PackagesService.GetInstallChoices", []string{name}, device)
	}

	out, err := json.MarshalIndent(map[string]any{
		"recordedWith": "TestWriteQMLFixtures, demo mode (" + device + ", OS " + firmware + ")",
		"responses":    record,
	}, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %d responses, %d of %d packages, to %s", len(record), len(kept), len(packages), path)
}
