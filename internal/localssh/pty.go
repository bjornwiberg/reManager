//go:build linux || darwin

package localssh

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// openPTY opens a pseudo-terminal pair. The master stays non-blocking so reads honor deadlines; Fd() is never called on it, as that would make it blocking.
func openPTY() (master, slave *os.File, err error) {
	master, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	var path string
	var unlockErr error
	if err := withFD(master, func(fd int) { path, unlockErr = unlockPTY(fd) }); err != nil {
		master.Close()
		return nil, nil, err
	}
	if unlockErr != nil {
		master.Close()
		return nil, nil, unlockErr
	}
	slave, err = os.OpenFile(path, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		master.Close()
		return nil, nil, err
	}
	return master, slave, nil
}

func setWinsize(master *os.File, rows, cols uint32) {
	if rows == 0 || cols == 0 {
		return
	}
	withFD(master, func(fd int) {
		unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &unix.Winsize{Row: uint16(rows), Col: uint16(cols)})
	})
}

func withFD(file *os.File, f func(fd int)) error {
	conn, err := file.SyscallConn()
	if err != nil {
		return err
	}
	return conn.Control(func(fd uintptr) { f(int(fd)) })
}
