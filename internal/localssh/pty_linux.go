//go:build linux

package localssh

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// unlockPTY unlocks the slave of an open /dev/ptmx and returns its path.
func unlockPTY(fd int) (string, error) {
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		return "", fmt.Errorf("unlock pty: %w", err)
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		return "", fmt.Errorf("pty number: %w", err)
	}
	return fmt.Sprintf("/dev/pts/%d", n), nil
}
