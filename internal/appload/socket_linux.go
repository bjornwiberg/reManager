//go:build linux

package appload

import "golang.org/x/sys/unix"

func socketType(sotype int) int { return sotype | unix.SOCK_CLOEXEC }

// Dial connects to the SOCK_SEQPACKET socket AppLoad passes as argv[1].
func Dial(path string) (*Conn, error) {
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_SEQPACKET|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	if err := unix.Connect(fd, &unix.SockaddrUnix{Name: path}); err != nil {
		unix.Close(fd)
		return nil, err
	}
	sc, err := newSocketConn(fd)
	if err != nil {
		return nil, err
	}
	return NewConn(sc), nil
}

func prepareTestPair(int) {}

// Listener accepts AppLoad-style connections; it is what AppLoad does on its side, for tests and the appload-mock helper.
type Listener struct {
	fd         int
	path       string
	persistent bool
}

// Listen creates a SOCK_SEQPACKET socket at path, as AppLoad's _listeningThread does: the file goes once a backend has connected.
func Listen(path string) (*Listener, error) {
	return listen(path, false)
}

// ListenPersistent is Listen for a socket that accepts any number of connections and keeps its file until Close.
func ListenPersistent(path string) (*Listener, error) {
	return listen(path, true)
}

func listen(path string, persistent bool) (*Listener, error) {
	unix.Unlink(path)
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_SEQPACKET|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	if err := unix.Bind(fd, &unix.SockaddrUnix{Name: path}); err != nil {
		unix.Close(fd)
		return nil, err
	}
	if err := unix.Listen(fd, 8); err != nil {
		unix.Close(fd)
		return nil, err
	}
	return &Listener{fd: fd, path: path, persistent: persistent}, nil
}

// Accept waits for a connection; a non-persistent listener then removes its socket file, as AppLoad does.
func (l *Listener) Accept() (*Conn, error) {
	for {
		fd, _, err := unix.Accept4(l.fd, unix.SOCK_CLOEXEC)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !l.persistent {
			unix.Unlink(l.path)
		}
		sc, err := newSocketConn(fd)
		if err != nil {
			return nil, err
		}
		return NewConn(sc), nil
	}
}

func (l *Listener) Close() error {
	unix.Unlink(l.path)
	return unix.Close(l.fd)
}
