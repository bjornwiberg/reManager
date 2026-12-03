package executor

import "fmt"

// xochitl.service allows 4 starts in 10 minutes; on the Paper Pro line the 5th fails the unit and its OnFailure reboots the tablet, so a user-requested start clears the count first.
func WithXochitlStartReset(cmd string) string {
	return "systemctl reset-failed xochitl 2>/dev/null; " + cmd
}

// Launcherctl is oxide's launcher switch, which Vellum installs with launcherctl-appload or launcherctl-oxide. When it is there, it owns
// starting and stopping the interface, so every start, stop and restart goes through it rather than xovi's scripts.
const (
	Launcherctl   = "/home/root/.vellum/bin/launcherctl"
	launcherShare = "/home/root/.vellum/share/launcherctl"
)

// XoviApp is the app a launcher that replaces xochitl runs xochitl with mods as (oxide's is xovi.oxide, from oxide-xovi). Launchers that
// are xochitl themselves (appload, none) list no such app.
const XoviApp = "xovi"

// StartXoviApp starts the xovi app when the current launcher has one and it is not running, waiting up to 20 s for a launcher that was
// just started to answer. A launcher without one (its app list has no xovi) is left alone at once.
var StartXoviApp = fmt.Sprintf(`for i in $(seq 20); do apps=$(%[1]s list-apps 2>/dev/null); `+
	`if printf '%%s\n' "$apps" | grep -qx %[2]s; then %[1]s list-running-apps 2>/dev/null | grep -qx %[2]s && break; %[1]s start-app %[2]s >/dev/null 2>&1 && break; `+
	`elif [ -n "$apps" ]; then break; fi; sleep 1; done; true`, Launcherctl, XoviApp)

// waitXoviAppStopped waits up to 10 s for the xovi app to leave the launcher's running apps.
var waitXoviAppStopped = fmt.Sprintf(`for i in $(seq 10); do %[1]s list-running-apps 2>/dev/null | grep -qx %[2]s || break; sleep 1; done`, Launcherctl, XoviApp)

// StartWithMods starts the interface with mods: with launcherctl its current launcher (and the xovi app, when the launcher runs mods as
// one), without it xovi's start script.
var StartWithMods = fmt.Sprintf(`if [ -x %[1]s ]; then %[1]s start-launcher; %[2]s; else /home/root/xovi/start; fi`, Launcherctl, StartXoviApp)

// StartWithoutMods starts stock xochitl, so no mod can crash it: with launcherctl, the current launcher is stopped and stock xochitl
// started (what launcherctl's own failure handler does), without it xovi's stock script.
var StartWithoutMods = fmt.Sprintf(`if [ -x %[1]s ]; then %[1]s stop-launcher; %[2]s/none start; else /home/root/xovi/stock; fi`, Launcherctl, launcherShare)

// RestartWithMods restarts the interface as the tablet is set up: with launcherctl, the launcher it has chosen (which also stops stock
// xochitl started by StartWithoutMods) and the xovi app, without it xovi's start script.
var RestartWithMods = fmt.Sprintf(`if [ -x %[1]s ]; then %[1]s restart-launcher; %[2]s; else /home/root/xovi/start; fi`, Launcherctl, StartXoviApp)

// RestartXochitlKeepingMods restarts the interface as it runs now. With launcherctl: only the xovi app when the launcher runs mods as one
// and it is running, otherwise the launcher. Without it, a plain restart would bring xochitl back without xovi, so a xochitl running
// xovi is restarted through xovi's own start script.
var RestartXochitlKeepingMods = fmt.Sprintf(`if [ -x %[1]s ]; then `+
	`if %[1]s list-running-apps 2>/dev/null | grep -qx %[2]s; then %[1]s stop-app %[2]s; %[3]s; else %[1]s restart-launcher; fi; %[4]s; `+
	`elif tr '\0' '\n' < /proc/$(pidof xochitl)/environ 2>/dev/null | grep -q 'LD_PRELOAD.*xovi'; then /home/root/xovi/start; else systemctl restart xochitl; fi`,
	Launcherctl, XoviApp, waitXoviAppStopped, StartXoviApp)
