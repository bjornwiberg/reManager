//go:build darwin

package localssh

import (
	"bytes"
	"fmt"
	"unsafe"

	"golang.org/x/sys/unix"
)

// unlockPTY grants and unlocks the slave of an open /dev/ptmx and returns its path. macOS is supported so the tests run on a Mac.
func unlockPTY(fd int) (string, error) {
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), unix.TIOCPTYGRANT, 0); errno != 0 {
		return "", fmt.Errorf("grant pty: %w", errno)
	}
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), unix.TIOCPTYUNLK, 0); errno != 0 {
		return "", fmt.Errorf("unlock pty: %w", errno)
	}
	name := make([]byte, 128)
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), unix.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name[0]))); errno != 0 {
		return "", fmt.Errorf("pty name: %w", errno)
	}
	if i := bytes.IndexByte(name, 0); i >= 0 {
		name = name[:i]
	}
	return string(name), nil
}
