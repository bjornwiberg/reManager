//go:build darwin

package appload

import (
	"errors"

	"golang.org/x/sys/unix"
)

// macOS cannot put SOCK_CLOEXEC in a socket type.
func socketType(sotype int) int { return sotype }

// Dial is only supported on Linux: macOS has no unix SOCK_SEQPACKET. Tests use SocketPair with SOCK_DGRAM.
func Dial(string) (*Conn, error) {
	return nil, errors.New("appload: SOCK_SEQPACKET needs Linux")
}

// A unix datagram on macOS can be no larger than the send buffer, 2 KiB by default; room for a MaxPart packet is enough for the tests.
func prepareTestPair(fd int) {
	unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_SNDBUF, 4*MaxPart)
	unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_RCVBUF, 16*MaxPart)
}

// Listener is only implemented on Linux.
type Listener struct{}

func Listen(string) (*Listener, error) { return nil, errors.New("appload: SOCK_SEQPACKET needs Linux") }
func ListenPersistent(string) (*Listener, error) {
	return nil, errors.New("appload: SOCK_SEQPACKET needs Linux")
}
func (*Listener) Accept() (*Conn, error) {
	return nil, errors.New("appload: SOCK_SEQPACKET needs Linux")
}
func (*Listener) Close() error { return nil }
