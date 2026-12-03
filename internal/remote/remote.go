// Package remote is how the backend runs commands and reaches files on the tablet: over SSH from another machine (the integration
// tests' client, reManager's own use), or directly on the tablet itself, where veManager runs (Local): plain processes and file calls,
// with no SSH involved.
package remote

import (
	"errors"
	"io"
	"os"
)

// Client is a connection to the tablet.
type Client interface {
	// NewSession starts a session that runs one command, as an SSH session does.
	NewSession() (Session, error)
	// Files gives access to the tablet's files; Close it when done.
	Files() (FS, error)
	// Keepalive checks the connection is still there.
	Keepalive() error
	Close() error
}

// Signal is a signal name as SSH names them (RFC 4254 6.10): "TERM", "KILL", "INT".
type Signal string

const (
	SIGTERM Signal = "TERM"
	SIGKILL Signal = "KILL"
	SIGINT  Signal = "INT"
)

// Session runs one command. Pipes are taken before Start; Wait returns its exit, an ExitError for a non-zero status.
type Session interface {
	StdinPipe() (io.WriteCloser, error)
	StdoutPipe() (io.Reader, error)
	StderrPipe() (io.Reader, error)
	// RequestPty runs the command on a terminal of that size.
	RequestPty(term string, rows, cols int) error
	Start(cmd string) error
	Wait() error
	Run(cmd string) error
	Output(cmd string) ([]byte, error)
	CombinedOutput(cmd string) ([]byte, error)
	// Signal signals the command and, on this tablet, its process group.
	Signal(sig Signal) error
	Close() error
}

// FS is the file calls the services make on the tablet.
type FS interface {
	Open(path string) (File, error)
	// Create creates or truncates a file for writing.
	Create(path string) (File, error)
	ReadDir(path string) ([]os.FileInfo, error)
	Stat(path string) (os.FileInfo, error)
	Lstat(path string) (os.FileInfo, error)
	RealPath(path string) (string, error)
	Remove(path string) error
	Chmod(path string, mode os.FileMode) error
	MkdirAll(path string) error
	// PosixRename renames, replacing an existing target.
	PosixRename(oldpath, newpath string) error
	Close() error
}

// File is an open file on the tablet.
type File interface {
	io.Reader
	io.Writer
	io.WriterAt
	io.Closer
}

// ExitError is a command that ran and exited with a non-zero status (or was killed by a signal).
type ExitError interface {
	error
	ExitStatus() int
}

// IsExit reports whether err is the command's own non-zero exit, rather than a failure to run it or to hear back.
func IsExit(err error) bool {
	var exit ExitError
	return errors.As(err, &exit)
}
