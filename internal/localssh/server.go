//go:build linux || darwin

// Package localssh is an SSH server that runs commands and serves files on the machine it runs on, for reManager running on the reMarkable itself.
//
// reManager's services talk to the tablet through *ssh.Client and SFTP. On the tablet, the client dials this server over an in-memory pipe instead
// of the network, so every service runs unchanged and the commands run locally. The server never listens on a socket: it accepts any credentials,
// which is only safe because the only way in is a connection the process hands it.
package localssh

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Server answers what reManager asks of the tablet's sshd: exec, the sftp subsystem, signals and exit codes.
// Terminals are supported for exec, because some maintenance commands ask for one (RequiresTerminal), but interactive shells are refused:
// only the out-of-scope Shell service asks for those.
type Server struct {
	// Shell runs each exec request as Shell -c command, as sshd does with the user's login shell. Default /bin/sh.
	Shell string
	// Dir is the working directory of commands and SFTP sessions, as sshd starts in the home directory. Default $HOME, else /.
	Dir string
	// Env is the environment of commands. Default os.Environ().
	Env []string
	// CommandLog, when set, gets one line per exec and subsystem request, for debugging on the tablet.
	CommandLog io.Writer

	config  *ssh.ServerConfig
	logMu   sync.Mutex
	initErr error
	once    sync.Once
}

func (s *Server) init() error {
	s.once.Do(func() {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			s.initErr = err
			return
		}
		signer, err := ssh.NewSignerFromKey(key)
		if err != nil {
			s.initErr = err
			return
		}
		s.config = &ssh.ServerConfig{
			PasswordCallback:  func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { return nil, nil },
			PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) { return nil, nil },
		}
		s.config.AddHostKey(signer)
		if s.Shell == "" {
			s.Shell = "/bin/sh"
		}
		if s.Dir == "" {
			s.Dir = os.Getenv("HOME")
		}
		if s.Dir == "" {
			s.Dir = "/"
		}
		if s.Env == nil {
			s.Env = os.Environ()
		}
	})
	return s.initErr
}

// Dial returns the client end of a connected pair of unix sockets whose other end this server serves.
// Not net.Pipe: it is unbuffered, and both sides of an SSH handshake write their version line before reading the other's.
func (s *Server) Dial() (net.Conn, error) {
	if err := s.init(); err != nil {
		return nil, err
	}
	client, server, err := socketPair()
	if err != nil {
		return nil, err
	}
	go s.ServeConn(server)
	return client, nil
}

func socketPair() (net.Conn, net.Conn, error) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("socketpair: %w", err)
	}
	conns := make([]net.Conn, 2)
	for i, fd := range fds {
		file := os.NewFile(uintptr(fd), "localssh")
		conn, err := net.FileConn(file)
		// FileConn dups the descriptor, so the original is closed either way.
		file.Close()
		if err != nil {
			for _, c := range conns[:i] {
				c.Close()
			}
			if i == 0 {
				syscall.Close(fds[1])
			}
			return nil, nil, fmt.Errorf("socketpair: %w", err)
		}
		conns[i] = conn
	}
	return conns[0], conns[1], nil
}

// ServeConn runs one SSH connection until the client closes it.
func (s *Server) ServeConn(conn net.Conn) error {
	defer conn.Close()
	if err := s.init(); err != nil {
		return err
	}
	_, channels, requests, err := ssh.NewServerConn(conn, s.config)
	if err != nil {
		return err
	}
	go ssh.DiscardRequests(requests)
	var sessions sync.WaitGroup
	for newChannel := range channels {
		if newChannel.ChannelType() != "session" {
			newChannel.Reject(ssh.UnknownChannelType, "only sessions are supported")
			continue
		}
		channel, requests, err := newChannel.Accept()
		if err != nil {
			continue
		}
		sessions.Add(1)
		go func() {
			defer sessions.Done()
			s.serveSession(channel, requests)
		}()
	}
	sessions.Wait()
	return nil
}

func (s *Server) log(kind, text string) {
	if s.CommandLog == nil {
		return
	}
	s.logMu.Lock()
	defer s.logMu.Unlock()
	fmt.Fprintf(s.CommandLog, "%s\t%s\n", kind, text)
}

// session is one SSH session channel; it runs at most one command or subsystem, as sshd does.
type session struct {
	server  *Server
	channel ssh.Channel
	mu      sync.Mutex
	started bool
	process *os.Process
	pending []syscall.Signal
	// Set by pty-req: exec then runs on a pseudo-terminal, as sshd does.
	pty        bool
	term       string
	rows, cols uint32
	master     *os.File
}

func (s *Server) serveSession(channel ssh.Channel, requests <-chan *ssh.Request) {
	sess := &session{server: s, channel: channel}
	defer channel.Close()
	for request := range requests {
		switch request.Type {
		case "exec":
			var payload struct{ Command string }
			if ssh.Unmarshal(request.Payload, &payload) != nil || !sess.claim() {
				request.Reply(false, nil)
				continue
			}
			request.Reply(true, nil)
			go sess.exec(payload.Command)
		case "subsystem":
			var payload struct{ Name string }
			if ssh.Unmarshal(request.Payload, &payload) != nil || payload.Name != "sftp" || !sess.claim() {
				request.Reply(false, nil)
				continue
			}
			request.Reply(true, nil)
			go sess.sftp()
		case "signal":
			var payload struct{ Name string }
			if ssh.Unmarshal(request.Payload, &payload) == nil {
				sess.signal(payload.Name)
			}
		case "pty-req":
			var payload struct {
				Term             string
				Cols, Rows, W, H uint32
				Modes            string
			}
			ok := ssh.Unmarshal(request.Payload, &payload) == nil && sess.requestPTY(payload.Term, payload.Rows, payload.Cols)
			request.Reply(ok, nil)
		case "window-change":
			var payload struct{ Cols, Rows, W, H uint32 }
			if ssh.Unmarshal(request.Payload, &payload) == nil {
				sess.resize(payload.Rows, payload.Cols)
			}
		default:
			// shell, env, x11 and agent forwarding: refused, as nothing in v1 needs them.
			if request.WantReply {
				request.Reply(false, nil)
			}
		}
	}
}

func (sess *session) claim() bool {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.started {
		return false
	}
	sess.started = true
	return true
}

// requestPTY records a pty-req; only one is allowed, and only before the command starts.
func (sess *session) requestPTY(term string, rows, cols uint32) bool {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.started || sess.pty {
		return false
	}
	sess.pty, sess.term, sess.rows, sess.cols = true, term, rows, cols
	return true
}

func (sess *session) resize(rows, cols uint32) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	sess.rows, sess.cols = rows, cols
	if sess.master != nil {
		setWinsize(sess.master, rows, cols)
	}
}

// ptyDrain is how long output may keep coming after the command exits, from processes it left holding the terminal, before the terminal closes.
const ptyDrain = time.Second

func (sess *session) exec(command string) {
	s := sess.server
	s.log("exec", command)
	cmd := exec.Command(s.Shell, "-c", command)
	cmd.Dir = s.Dir
	cmd.Env = s.Env

	sess.mu.Lock()
	usePTY, term, rows, cols := sess.pty, sess.term, sess.rows, sess.cols
	sess.mu.Unlock()

	var outputDone chan struct{}
	var master *os.File
	var err error
	if usePTY {
		var slave *os.File
		master, slave, err = openPTY()
		if err == nil {
			setWinsize(master, rows, cols)
			if term != "" {
				cmd.Env = append(append([]string{}, cmd.Env...), "TERM="+term)
			}
			cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
			// A new session with the terminal as its controlling tty, as sshd gives a command with a pty.
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
			err = cmd.Start()
			slave.Close()
		}
		if err == nil {
			sess.mu.Lock()
			sess.master = master
			sess.mu.Unlock()
			go io.Copy(master, sess.channel)
			outputDone = make(chan struct{})
			go func() {
				io.Copy(sess.channel, master)
				close(outputDone)
			}()
		} else if master != nil {
			master.Close()
		}
	} else {
		cmd.Stdout = sess.channel
		cmd.Stderr = sess.channel.Stderr()
		// Its own process group, so a signal from the client reaches the whole command, not only the shell.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		// Stdin goes through a pipe, not cmd.Stdin, so Wait does not wait on a client that never closes its end.
		var stdin io.WriteCloser
		stdin, err = cmd.StdinPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err == nil {
			go func() {
				io.Copy(stdin, sess.channel)
				stdin.Close()
			}()
		}
	}
	if err != nil {
		fmt.Fprintf(sess.channel.Stderr(), "%s: %v\n", s.Shell, err)
		sendExitStatus(sess.channel, 127)
		sess.channel.Close()
		return
	}

	sess.mu.Lock()
	sess.process = cmd.Process
	pending := sess.pending
	sess.pending = nil
	sess.mu.Unlock()
	for _, sig := range pending {
		signalCommand(cmd.Process.Pid, sig)
	}

	err = cmd.Wait()
	sess.mu.Lock()
	sess.process = nil
	sess.mu.Unlock()
	if master != nil {
		// The output ends when every holder of the terminal has closed it; a background process the command left behind may never do that.
		select {
		case <-outputDone:
		case <-time.After(ptyDrain):
			master.SetReadDeadline(time.Now())
			<-outputDone
		}
		sess.mu.Lock()
		sess.master = nil
		sess.mu.Unlock()
		master.Close()
	}

	var exitErr *exec.ExitError
	switch {
	case err == nil:
		sendExitStatus(sess.channel, 0)
	case errors.As(err, &exitErr):
		if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			sendExitSignal(sess.channel, signalName(status.Signal()))
		} else {
			sendExitStatus(sess.channel, exitErr.ExitCode())
		}
	default:
		// The command ran but its output could not be copied, which means the client went away.
		sendExitStatus(sess.channel, 255)
	}
	sess.channel.CloseWrite()
	sess.channel.Close()
}

func (sess *session) sftp() {
	s := sess.server
	s.log("subsystem", "sftp")
	server, err := sftp.NewServer(sess.channel, sftp.WithServerWorkingDirectory(s.Dir))
	if err == nil {
		err = server.Serve()
		server.Close()
	}
	if err != nil && !errors.Is(err, io.EOF) {
		sendExitStatus(sess.channel, 1)
	} else {
		sendExitStatus(sess.channel, 0)
	}
	sess.channel.Close()
}

func (sess *session) signal(name string) {
	sig, ok := signals[strings.TrimPrefix(name, "SIG")]
	if !ok {
		return
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.process == nil {
		// A signal sent between the exec request and the start reaches the command once it starts.
		if sess.started {
			sess.pending = append(sess.pending, sig)
		}
		return
	}
	signalCommand(sess.process.Pid, sig)
}

// signalCommand signals the shell first, as sshd does, then the rest of its process group.
// Signaling the group alone lets the shell lose the race: its child dies first, and the shell can reap it and carry on to the next command.
// A child the shell is forking at that moment is not in the group yet and misses the signal (4 runs in 30 on Linux), so a signal that
// ends processes goes to the group again a few times, until the group is gone.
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
	"ABRT": syscall.SIGABRT,
	"ALRM": syscall.SIGALRM,
	"FPE":  syscall.SIGFPE,
	"HUP":  syscall.SIGHUP,
	"ILL":  syscall.SIGILL,
	"INT":  syscall.SIGINT,
	"KILL": syscall.SIGKILL,
	"PIPE": syscall.SIGPIPE,
	"QUIT": syscall.SIGQUIT,
	"SEGV": syscall.SIGSEGV,
	"TERM": syscall.SIGTERM,
	"USR1": syscall.SIGUSR1,
	"USR2": syscall.SIGUSR2,
}

func signalName(sig syscall.Signal) string {
	for name, s := range signals {
		if s == sig {
			return name
		}
	}
	return fmt.Sprintf("%d", int(sig))
}

func sendExitStatus(channel ssh.Channel, code int) {
	payload := make([]byte, 4)
	binary.BigEndian.PutUint32(payload, uint32(code))
	channel.SendRequest("exit-status", false, payload)
}

func sendExitSignal(channel ssh.Channel, name string) {
	channel.SendRequest("exit-signal", false, ssh.Marshal(struct {
		Signal     string
		CoreDumped bool
		Message    string
		Lang       string
	}{name, false, "", ""}))
}
