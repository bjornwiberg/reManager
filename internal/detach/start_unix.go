//go:build linux || darwin

package detach

import (
	"os"
	"os/exec"
	"syscall"
)

// Start runs path with args in a new session, with stdin from /dev/null and output appended to logPath, and does not wait for it.
// The child is reparented to init when the caller exits; it must call LeaveServiceCgroup itself to also outlive the caller's service.
func Start(path string, args []string, logPath string) (int, error) {
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return 0, err
	}
	defer log.Close()
	cmd := exec.Command(path, args...)
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	// Reap it in the background should it exit while the caller still runs, so it does not linger as a zombie.
	go cmd.Wait()
	return pid, nil
}
