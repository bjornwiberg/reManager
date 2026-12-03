//go:build linux || darwin

package remote

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// Local is the tablet veManager runs on: commands are processes started with /bin/sh -c, files are reached with plain file calls.
// Nothing listens and nothing is dialled.
func Local() Client { return localClient{} }

type localClient struct{}

func (localClient) NewSession() (Session, error) { return &localSession{}, nil }
func (localClient) Files() (FS, error)           { return osFS{}, nil }
func (localClient) Keepalive() error             { return nil }
func (localClient) Close() error                 { return nil }

// ptyDrain is how long output may keep coming after the command exits, from processes it left holding the terminal, before the terminal
// closes.
const ptyDrain = time.Second

// localSession runs one command as a process, with SSH's session semantics: its own process group, so a signal reaches the whole
// command; output pipes that end once the command has exited and its output is read; a terminal on request.
type localSession struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	started bool
	waited  bool
	pending []syscall.Signal
	exited  chan struct{} // closed once the command has exited and its output is closed
	exitErr error

	stdin          io.WriteCloser
	stdinRead      *os.File // the command's end of stdin, closed in this process once it starts
	stdout, stderr *io.PipeWriter
	stdoutR        io.Reader
	stderrR        io.Reader
	combined       bool // stderr goes to stdout (CombinedOutput)

	pty        bool
	term       string
	rows, cols int
	master     *os.File
}

func (s *localSession) StdinPipe() (io.WriteCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started || s.stdin != nil {
		return nil, errors.New("remote: StdinPipe after Start or twice")
	}
	if s.pty {
		s.stdin = &lazyMasterWriter{s: s}
		return s.stdin, nil
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	s.stdinRead, s.stdin = r, w
	return w, nil
}

func (s *localSession) StdoutPipe() (io.Reader, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started || s.stdoutR != nil {
		return nil, errors.New("remote: StdoutPipe after Start or twice")
	}
	r, w := io.Pipe()
	s.stdoutR, s.stdout = r, w
	return r, nil
}

func (s *localSession) StderrPipe() (io.Reader, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started || s.stderrR != nil {
		return nil, errors.New("remote: StderrPipe after Start or twice")
	}
	r, w := io.Pipe()
	s.stderrR, s.stderr = r, w
	return r, nil
}

func (s *localSession) RequestPty(term string, rows, cols int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started || s.pty || s.stdin != nil {
		return errors.New("remote: RequestPty after Start, after StdinPipe, or twice")
	}
	s.pty, s.term, s.rows, s.cols = true, term, rows, cols
	return nil
}

func workDir() string {
	if home := os.Getenv("HOME"); home != "" {
		return home
	}
	return "/"
}

func (s *localSession) Start(command string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return errors.New("remote: session already started")
	}
	s.started = true
	cmd := exec.Command("/bin/sh", "-c", command)
	cmd.Dir = workDir()
	cmd.Env = os.Environ()
	if s.pty {
		master, slave, err := openPTY()
		if err != nil {
			return fmt.Errorf("could not open a terminal: %w", err)
		}
		setWinsize(master, uint32(s.rows), uint32(s.cols))
		if s.term != "" {
			cmd.Env = append(cmd.Env, "TERM="+s.term)
		}
		cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
		// A new session with the terminal as its controlling tty, as sshd gives a command with a pty.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
		err = cmd.Start()
		slave.Close()
		if err != nil {
			master.Close()
			return err
		}
		s.master = master
		// The terminal carries both output streams, as over SSH.
		if s.stdout != nil {
			go func(w *io.PipeWriter) { io.Copy(w, master); w.Close() }(s.stdout)
		}
		if s.stderr != nil {
			s.stderr.Close()
		}
	} else {
		if s.stdinRead != nil {
			cmd.Stdin = s.stdinRead
		}
		// Writers that are not files: exec copies into them, and Wait returns once the command and the copying are done.
		if s.stdout != nil {
			cmd.Stdout = s.stdout
		}
		if s.stderr != nil {
			cmd.Stderr = s.stderr
		} else if s.combined {
			cmd.Stderr = s.stdout // the same writer: exec gives both one pipe
		}
		// Its own process group, so a signal reaches the whole command, not only the shell.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := cmd.Start(); err != nil {
			s.closeOutputs(err)
			return err
		}
		if s.stdinRead != nil {
			s.stdinRead.Close()
		}
	}
	s.cmd = cmd
	s.reap(cmd, s.master)
	for _, sig := range s.pending {
		signalCommand(cmd.Process.Pid, sig)
	}
	s.pending = nil
	return nil
}

func (s *localSession) closeOutputs(err error) {
	if s.stdout != nil {
		s.stdout.CloseWithError(err)
	}
	if s.stderr != nil {
		s.stderr.CloseWithError(err)
	}
}

// reap waits for the command in the background from Start, so its output ends when it exits (as over SSH), whether or not Wait is
// called yet.
func (s *localSession) reap(cmd *exec.Cmd, master *os.File) {
	s.exited = make(chan struct{})
	go func() {
		err := cmd.Wait()
		if master != nil {
			// The output ends when every holder of the terminal has closed it; a background process the command left behind may never do that.
			time.AfterFunc(ptyDrain, func() { master.SetReadDeadline(time.Now()) })
		} else {
			s.closeOutputs(nil)
		}
		s.mu.Lock()
		s.exitErr = exitError(err)
		s.mu.Unlock()
		close(s.exited)
	}()
}

func (s *localSession) Wait() error {
	s.mu.Lock()
	exited := s.exited
	if exited == nil || s.waited {
		s.mu.Unlock()
		return errors.New("remote: Wait without Start, or twice")
	}
	s.waited = true
	s.mu.Unlock()
	<-exited
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exitErr
}

// localExit is a command's non-zero exit, as ssh.ExitError is over SSH.
type localExit struct {
	status int
	signal string
}

func (e *localExit) ExitStatus() int { return e.status }
func (e *localExit) Error() string {
	if e.signal != "" {
		return "Process exited with signal " + e.signal
	}
	return fmt.Sprintf("Process exited with status %d", e.status)
}

func exitError(err error) error {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return err
	}
	if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return &localExit{status: -1, signal: signalName(status.Signal())}
	}
	return &localExit{status: exitErr.ExitCode()}
}

func (s *localSession) Run(cmd string) error {
	if err := s.Start(cmd); err != nil {
		return err
	}
	return s.Wait()
}

func (s *localSession) Output(cmd string) ([]byte, error) {
	stdout, err := s.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	done := make(chan struct{})
	go func() { io.Copy(&buf, stdout); close(done) }()
	err = s.Run(cmd)
	<-done
	return buf.Bytes(), err
}

func (s *localSession) CombinedOutput(cmd string) ([]byte, error) {
	r, w := io.Pipe()
	s.mu.Lock()
	if s.started || s.stdout != nil || s.stderr != nil {
		s.mu.Unlock()
		return nil, errors.New("remote: CombinedOutput after Start or with pipes")
	}
	// One writer for both streams, so the output keeps its order.
	s.stdout, s.stdoutR, s.combined = w, r, true
	s.mu.Unlock()
	var buf bytes.Buffer
	done := make(chan struct{})
	go func() { io.Copy(&buf, r); close(done) }()
	err := s.Run(cmd)
	if err != nil && s.cmd == nil {
		w.CloseWithError(err)
	}
	<-done
	return buf.Bytes(), err
}

func (s *localSession) Signal(sig Signal) error {
	n, ok := signals[string(sig)]
	if !ok {
		return fmt.Errorf("remote: unknown signal %q", sig)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd == nil {
		// A signal sent before the command starts reaches it once it starts, as over SSH.
		s.pending = append(s.pending, n)
		return nil
	}
	select {
	case <-s.exited:
		return nil // already exited: its PID may belong to another process now
	default:
	}
	signalCommand(s.cmd.Process.Pid, n)
	return nil
}

// Close lets go of the session. As over SSH, it does not stop a command that is still running: stop it with Signal first.
func (s *localSession) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeOutputs(io.ErrClosedPipe)
	if s.stdin != nil {
		s.stdin.Close()
	}
	if s.master != nil {
		s.master.Close()
	}
	return nil
}

// lazyMasterWriter writes to the terminal once the command has started on it.
type lazyMasterWriter struct{ s *localSession }

func (w *lazyMasterWriter) Write(p []byte) (int, error) {
	w.s.mu.Lock()
	master := w.s.master
	w.s.mu.Unlock()
	if master == nil {
		return 0, errors.New("remote: terminal not open")
	}
	return master.Write(p)
}

func (w *lazyMasterWriter) Close() error { return nil }

// signalCommand signals the shell first, as sshd does, then the rest of its process group.
// Signaling the group alone lets the shell lose the race: its child dies first, and the shell can reap it and carry on to the next command.
// A child the shell is forking at that moment is not in the group yet and misses the signal, so a signal that ends processes goes to the
// group again a few times, until the group is gone.
func signalCommand(pid int, sig syscall.Signal) {
	syscall.Kill(pid, sig)
	syscall.Kill(-pid, sig)
	if !terminating[sig] {
		return
	}
	go func() {
		for _, wait := range resignalAfter {
			time.Sleep(wait)
			if syscall.Kill(-pid, 0) != nil {
				return
			}
			syscall.Kill(-pid, sig)
		}
	}()
}

var resignalAfter = []time.Duration{50 * time.Millisecond, 200 * time.Millisecond, 750 * time.Millisecond}

var terminating = map[syscall.Signal]bool{
	syscall.SIGHUP: true, syscall.SIGINT: true, syscall.SIGQUIT: true, syscall.SIGTERM: true, syscall.SIGKILL: true,
}

// The signal names RFC 4254 section 6.10 defines.
var signals = map[string]syscall.Signal{
	"ABRT": syscall.SIGABRT, "ALRM": syscall.SIGALRM, "FPE": syscall.SIGFPE, "HUP": syscall.SIGHUP, "ILL": syscall.SIGILL,
	"INT": syscall.SIGINT, "KILL": syscall.SIGKILL, "PIPE": syscall.SIGPIPE, "QUIT": syscall.SIGQUIT, "SEGV": syscall.SIGSEGV,
	"TERM": syscall.SIGTERM, "USR1": syscall.SIGUSR1, "USR2": syscall.SIGUSR2,
}

func signalName(sig syscall.Signal) string {
	for name, s := range signals {
		if s == sig {
			return name
		}
	}
	return fmt.Sprintf("%d", int(sig))
}

// osFS is the tablet's files, through plain file calls. Relative paths are from the home directory, as over SFTP.
type osFS struct{}

func abs(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(workDir(), path)
}

func (osFS) Open(path string) (File, error) { return os.Open(abs(path)) }
func (osFS) Create(path string) (File, error) {
	return os.OpenFile(abs(path), os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o644)
}
func (osFS) ReadDir(path string) ([]os.FileInfo, error) {
	entries, err := os.ReadDir(abs(path))
	if err != nil {
		return nil, err
	}
	infos := make([]os.FileInfo, 0, len(entries))
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil {
			infos = append(infos, info)
		}
	}
	return infos, nil
}
func (osFS) Stat(path string) (os.FileInfo, error)     { return os.Stat(abs(path)) }
func (osFS) Lstat(path string) (os.FileInfo, error)    { return os.Lstat(abs(path)) }
func (osFS) RealPath(path string) (string, error)      { return filepath.EvalSymlinks(abs(path)) }
func (osFS) Remove(path string) error                  { return os.Remove(abs(path)) }
func (osFS) Chmod(path string, mode os.FileMode) error { return os.Chmod(abs(path), mode) }
func (osFS) PosixRename(oldpath, newpath string) error { return os.Rename(abs(oldpath), abs(newpath)) }
func (osFS) MkdirAll(path string) error                { return os.MkdirAll(abs(path), 0o755) }
func (osFS) Close() error                              { return nil }
