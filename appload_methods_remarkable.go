//go:build remarkable

package main

// appLoadMethods is every service method the on-device frontend may call: the v1 scope of docs/port (packages, operations, device, part of
// config and system settings). Everything else (files, shell, OS switching, support, connection management) is left out, because the
// tablet is always "connected" to itself and v1 does not offer it. Names are as in frontend/bindings, Service.Method.
var appLoadMethods = []string{
	// Packages: catalog, details, favorites and follows.
	"PackagesService.CatalogLoadFailed",
	"PackagesService.RefreshMetadata",
	"PackagesService.GetPackages",
	"PackagesService.GetPackageForOS",
	"PackagesService.GetPackageReleases",
	"PackagesService.GetReadmeContent",
	"PackagesService.GetFavorites",
	"PackagesService.ToggleFavorite",
	"PackagesService.GetFollows",
	"PackagesService.ToggleFollow",
	"PackagesService.SetPackageSeen",
	// Packages: installed state and compatibility.
	"PackagesService.GetInstalledPackagesWithOsCheck",
	"PackagesService.GetInstalledPackagesWithVersions",
	"PackagesService.CheckOSCompatibility",
	// The OS versions reMarkable offers, for the System view's review of whether the installed mods have builds for the newest.
	// Installing one stays with the tablet's own Settings: an OS update turns mods off.
	"OSService.GetAvailableOSVersions",
	"PackagesService.GetPackageCompatibilityStatus",
	// Packages: staged changes, simulated first, then run as operations.
	"PackagesService.GetInstallChoices",
	"PackagesService.GetPackageConflicts",
	"PackagesService.SimulateInstall",
	"PackagesService.SimulateUninstall",
	"PackagesService.InstallPackages",
	"PackagesService.UninstallPackages",
	"PackagesService.GetUpgradeCandidates",
	"PackagesService.RunPackageUpgrade",
	"PackagesService.RunUpgrade",
	// Packages: maintenance commands and system tasks (automatic OS updates is a system task).
	"PackagesService.GetAllMaintenanceCommands",
	"PackagesService.RunMaintenanceCommand",
	"PackagesService.GetSystemTasksInfo",
	"PackagesService.RunSystemTask",
	"PackagesService.RunReenable",

	// Operations: prompts during an operation, and cancel.
	"OperationsService.PendingOperationPrompt",
	"OperationsService.RespondToOperation",
	"OperationsService.CancelOperation",

	// Device: info, time zone, OS update status, xochitl status.
	"DeviceService.GetDeviceInfo",
	"DeviceService.GetDeviceArchitecture",
	"DeviceService.GetUpdateServiceStatus",
	"DeviceService.GetXochitlStatus",
	"DeviceService.GetXochitlStatusQuick",
	"DeviceService.CheckHashtabVersion",
	"DeviceService.GetTimezoneStatus",
	"DeviceService.SaveDeviceTimezone",
	"DeviceService.SetDeviceTimezone",

	// Config: restart the interface, rescan the library, sleep screen.
	"ConfigService.RestartXochitl",
	"ConfigService.RescanLibrary",
	"ConfigService.IsSleepScreenSupported",
	"ConfigService.GetSleepScreen",
	"ConfigService.SetSleepScreen",
	"ConfigService.ResetSleepScreen",

	// System: version and settings.
	"SystemService.GetAppVersion",
	"SystemService.GetSettings",
	"SystemService.UpdateSettings",

	// Connection: the state of the local connection, for a frontend that attaches after it was made.
	"ConnectionService.GetCurrentConnection",
	"ConnectionService.ResendConnectState",
}
