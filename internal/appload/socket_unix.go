//go:build linux || darwin

package appload

import (
	"errors"
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// socketConn is a packet socket read and written with recvmsg and sendmsg, because net.Conn's Read reports a zero-length packet as io.EOF.
type socketConn struct {
	file *os.File
	raw  syscall.RawConn
}

func newSocketConn(fd int) (*socketConn, error) {
	if err := unix.SetNonblock(fd, true); err != nil {
		unix.Close(fd)
		return nil, err
	}
	file := os.NewFile(uintptr(fd), "appload")
	raw, err := file.SyscallConn()
	if err != nil {
		file.Close()
		return nil, err
	}
	return &socketConn{file: file, raw: raw}, nil
}

func (s *socketConn) ReadPacket(buf []byte) (int, error) {
	var n int
	var recvErr error
	err := s.raw.Read(func(fd uintptr) bool {
		var flags int
		n, _, flags, _, recvErr = unix.Recvmsg(int(fd), buf, nil, 0)
		if errors.Is(recvErr, unix.EAGAIN) {
			return false
		}
		if recvErr == nil && flags&unix.MSG_TRUNC != 0 {
			recvErr = ErrTooLong
		}
		return true
	})
	if err != nil {
		return 0, err
	}
	return n, recvErr
}

func (s *socketConn) WritePacket(p []byte) error {
	for attempt := 0; ; attempt++ {
		var sendErr error
		err := s.raw.Write(func(fd uintptr) bool {
			sendErr = unix.Sendmsg(int(fd), p, nil, nil, 0)
			return !errors.Is(sendErr, unix.EAGAIN)
		})
		if err != nil {
			return err
		}
		// A full unix datagram socket on macOS answers ENOBUFS instead of blocking, and polls as writable meanwhile, so wait it out here.
		if errors.Is(sendErr, unix.ENOBUFS) && attempt < 1000 {
			time.Sleep(time.Millisecond)
			continue
		}
		return sendErr
	}
}

func (s *socketConn) Close() error { return s.file.Close() }

// SocketPair returns two connected packet sockets of the given type (unix.SOCK_SEQPACKET on Linux; unix.SOCK_DGRAM also keeps boundaries
// and works on macOS, which has no unix SEQPACKET). For tests.
func SocketPair(sotype int) (PacketConn, PacketConn, error) {
	fds, err := unix.Socketpair(unix.AF_UNIX, socketType(sotype), 0)
	if err != nil {
		return nil, nil, err
	}
	prepareTestPair(fds[0])
	prepareTestPair(fds[1])
	a, err := newSocketConn(fds[0])
	if err != nil {
		unix.Close(fds[1])
		return nil, nil, err
	}
	b, err := newSocketConn(fds[1])
	if err != nil {
		a.Close()
		return nil, nil, err
	}
	return a, b, nil
}
