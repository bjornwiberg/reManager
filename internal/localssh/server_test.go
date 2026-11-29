//go:build linux || darwin

package localssh

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// connect dials the server the way reManager's connection service does: ssh.NewClientConn over the dialed conn, password auth, any host key.
func connect(t *testing.T, s *Server) *ssh.Client {
	t.Helper()
	conn, err := s.Dial()
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{ssh.Password("anything")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, "local", config)
	if err != nil {
		t.Fatal(err)
	}
	client := ssh.NewClient(c, chans, reqs)
	t.Cleanup(func() { client.Close() })
	return client
}

func newServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	return &Server{Dir: dir, Env: append(os.Environ(), "HOME="+dir)}, dir
}

func run(t *testing.T, client *ssh.Client, command string) (stdout, stderr string, err error) {
	t.Helper()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	var out, errOut bytes.Buffer
	session.Stdout = &out
	session.Stderr = &errOut
	err = session.Run(command)
	return out.String(), errOut.String(), err
}

func TestExecSeparatesStdoutAndStderr(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	stdout, stderr, err := run(t, client, "echo out; echo err >&2")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "out\n" || stderr != "err\n" {
		t.Errorf("stdout %q stderr %q", stdout, stderr)
	}
}

func TestExecReportsTheExitCode(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	_, _, err := run(t, client, "exit 3")
	var exitErr *ssh.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitStatus() != 3 {
		t.Errorf("err = %v, want exit status 3", err)
	}
}

func TestExecRunsInTheWorkingDirectoryWithTheEnvironment(t *testing.T) {
	s, dir := newServer(t)
	s.Env = append(s.Env, "REMANAGER_LOCALSSH_TEST=yes")
	client := connect(t, s)
	stdout, _, err := run(t, client, `pwd -P; echo "$REMANAGER_LOCALSSH_TEST"`)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(dir)
	if stdout != want+"\nyes\n" {
		t.Errorf("stdout %q, want %q and yes", stdout, want)
	}
}

func TestExecMissingCommandExits127(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	_, _, err := run(t, client, "definitely-not-a-command-remanager")
	var exitErr *ssh.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitStatus() != 127 {
		t.Errorf("err = %v, want exit status 127", err)
	}
}

func TestExecPassesStdinAndEndsOnItsEOF(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	session.Stdin = strings.NewReader("hello\n")
	out, err := session.Output("cat")
	if err != nil || string(out) != "hello\n" {
		t.Errorf("cat = %q, %v", out, err)
	}
}

// A command that ignores stdin finishes even though the client never closes its end, as with a session whose stdin pipe was opened and kept.
func TestExecFinishesWithStdinStillOpen(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if _, err := session.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- session.Run("true") }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the command never finished while stdin stayed open")
	}
}

// Stopping an operation signals its session, and the signal must reach the command the shell started, not only the shell.
func TestSignalReachesTheWholeCommand(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	stdout, _ := session.StdoutPipe()
	if err := session.Start("echo started; sleep 30; echo not-reached"); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(stdout)
	if line, _ := reader.ReadString('\n'); line != "started\n" {
		t.Fatalf("first line %q", line)
	}
	start := time.Now()
	if err := session.Signal(ssh.SIGTERM); err != nil {
		t.Fatal(err)
	}
	err = session.Wait()
	var exitErr *ssh.ExitError
	if !errors.As(err, &exitErr) || exitErr.Signal() != "TERM" {
		t.Errorf("err = %v, want exit-signal TERM", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("the command took %v to stop", elapsed)
	}
	if rest, _ := io.ReadAll(reader); strings.Contains(string(rest), "not-reached") {
		t.Error("the command kept running after SIGTERM")
	}
}

// reManager's streaming commands print their shell's PID, and a stop kills that process tree from a second session (shared.go, stopStreamingCommands).
// reManager finds the tree through /proc, which macOS lacks, so this kills it with pkill -P; the integration test runs the real script on Linux.
func TestStreamingStopByPIDFromASecondSession(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	stdout, _ := session.StdoutPipe()
	if err := session.Start("echo remanager-pid:$$; sleep 30"); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(stdout).ReadString('\n')
	pid, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(line), "remanager-pid:"))
	if err != nil {
		t.Fatalf("pid line %q", line)
	}
	if _, _, err := run(t, client, "pkill -TERM -P "+strconv.Itoa(pid)+"; kill -TERM "+strconv.Itoa(pid)); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- session.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("the killed command reported success")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the command outlived kill -TERM of its PID")
	}
}

func TestSessionsRunConcurrently(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	var wg sync.WaitGroup
	start := time.Now()
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			stdout, _, err := run(t, client, "sleep 1; echo "+strconv.Itoa(i))
			if err != nil || stdout != strconv.Itoa(i)+"\n" {
				t.Errorf("session %d: %q %v", i, stdout, err)
			}
		}()
	}
	wg.Wait()
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Errorf("8 one-second sessions took %v; they ran one at a time", elapsed)
	}
}

func TestLargeOutputArrivesWhole(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	stdout, _, err := run(t, client, "head -c 3000000 /dev/zero | tr '\\0' x")
	if err != nil || len(stdout) != 3000000 {
		t.Errorf("got %d bytes, %v", len(stdout), err)
	}
}

func TestSFTPReadsAndWritesLocalFiles(t *testing.T) {
	s, dir := newServer(t)
	client := connect(t, s)
	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		t.Fatal(err)
	}
	defer sftpClient.Close()

	file, err := sftpClient.Create(filepath.Join(dir, "written.txt"))
	if err != nil {
		t.Fatal(err)
	}
	file.Write([]byte("from sftp"))
	file.Close()
	if data, _ := os.ReadFile(filepath.Join(dir, "written.txt")); string(data) != "from sftp" {
		t.Errorf("file on disk %q", data)
	}

	os.WriteFile(filepath.Join(dir, "local.txt"), []byte("from disk"), 0o644)
	file, err = sftpClient.Open("local.txt")
	if err != nil {
		t.Fatal("relative paths start in Dir:", err)
	}
	data, _ := io.ReadAll(file)
	file.Close()
	if string(data) != "from disk" {
		t.Errorf("read %q", data)
	}
}

func TestRefusesShells(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Shell(); err == nil {
		t.Error("shell was accepted")
	}
}

func ptySession(t *testing.T, client *ssh.Client) *ssh.Session {
	t.Helper()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	// The same request reManager's runOperationCommand makes for a RequiresTerminal command.
	if err := session.RequestPty("xterm-256color", 40, 120, ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 14400, ssh.TTY_OP_OSPEED: 14400}); err != nil {
		t.Fatal(err)
	}
	return session
}

func TestPTYGivesATerminalWithItsSizeAndType(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	out, err := ptySession(t, client).Output(`test -t 0 && test -t 1 && echo tty; stty size; echo "$TERM"`)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.ReplaceAll(string(out), "\r\n", "\n"); got != "tty\n40 120\nxterm-256color\n" {
		t.Errorf("output %q", got)
	}
}

func TestPTYReportsTheExitCode(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	err := ptySession(t, client).Run("echo bye; exit 4")
	var exitErr *ssh.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitStatus() != 4 {
		t.Errorf("err = %v, want exit status 4", err)
	}
}

// xovi's start script leaves xochitl running; the session must end when the script does, not when everything it started has exited.
func TestPTYSessionEndsWhenTheCommandDoesDespiteBackgroundProcesses(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	session := ptySession(t, client)
	start := time.Now()
	out, err := session.Output("sleep 30 & echo started")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "started") {
		t.Errorf("output %q", out)
	}
	if elapsed := time.Since(start); elapsed > ptyDrain+3*time.Second {
		t.Errorf("the session took %v; it waited for the background process", elapsed)
	}
}

func TestPTYPassesInputToTheCommand(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	session := ptySession(t, client)
	stdin, _ := session.StdinPipe()
	var out bytes.Buffer
	session.Stdout = &out
	if err := session.Start("read answer; echo got-$answer"); err != nil {
		t.Fatal(err)
	}
	stdin.Write([]byte("yes\n"))
	if err := session.Wait(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "got-yes") {
		t.Errorf("output %q", out.String())
	}
}

func TestPTYSignalStopsTheCommand(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	session := ptySession(t, client)
	stdout, _ := session.StdoutPipe()
	if err := session.Start("echo started; sleep 30"); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(stdout)
	if line, _ := reader.ReadString('\n'); !strings.HasPrefix(line, "started") {
		t.Fatalf("first line %q", line)
	}
	go io.Copy(io.Discard, reader)
	session.Signal(ssh.SIGTERM)
	done := make(chan error, 1)
	go func() { done <- session.Wait() }()
	select {
	case err := <-done:
		var exitErr *ssh.ExitError
		if !errors.As(err, &exitErr) || exitErr.Signal() != "TERM" {
			t.Errorf("err = %v, want exit-signal TERM", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SIGTERM did not stop the command")
	}
}

func TestOneCommandPerSession(t *testing.T) {
	s, _ := newServer(t)
	client := connect(t, s)
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Start("sleep 1"); err != nil {
		t.Fatal(err)
	}
	ok, err := session.SendRequest("exec", true, ssh.Marshal(struct{ Command string }{"true"}))
	if err == nil && ok {
		t.Error("a second exec on the same session was accepted")
	}
}

func TestCommandLogRecordsRequests(t *testing.T) {
	s, _ := newServer(t)
	var log bytes.Buffer
	s.CommandLog = &log
	client := connect(t, s)
	run(t, client, "echo logged")
	if !strings.Contains(log.String(), "exec\techo logged\n") {
		t.Errorf("log %q", log.String())
	}
}

// The client end supports deadlines, which the connection service sets around the handshake.
func TestDialSupportsDeadlines(t *testing.T) {
	s, _ := newServer(t)
	conn, err := s.Dial()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
}
