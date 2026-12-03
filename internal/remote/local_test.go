//go:build linux || darwin

package remote

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func session(t *testing.T) Session {
	t.Helper()
	s, err := Local().NewSession()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func exitStatus(err error) int {
	var exit ExitError
	if errors.As(err, &exit) {
		return exit.ExitStatus()
	}
	return -100
}

func TestLocalSeparatesStdoutAndStderr(t *testing.T) {
	s := session(t)
	stdout, _ := s.StdoutPipe()
	stderr, _ := s.StderrPipe()
	var out, errOut string
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { b, _ := io.ReadAll(stdout); out = string(b); wg.Done() }()
	go func() { b, _ := io.ReadAll(stderr); errOut = string(b); wg.Done() }()
	if err := s.Start("echo out; echo err >&2"); err != nil {
		t.Fatal(err)
	}
	if err := s.Wait(); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if out != "out\n" || errOut != "err\n" {
		t.Errorf("stdout %q stderr %q", out, errOut)
	}
}

func TestLocalCombinedOutputKeepsOrder(t *testing.T) {
	out, err := session(t).CombinedOutput("echo one; echo two >&2; echo three")
	if err != nil || string(out) != "one\ntwo\nthree\n" {
		t.Errorf("combined %q, %v", out, err)
	}
}

func TestLocalReportsTheExitCode(t *testing.T) {
	if err := session(t).Run("exit 3"); exitStatus(err) != 3 || !IsExit(err) {
		t.Errorf("err = %v, want exit status 3", err)
	}
	if _, err := session(t).Output("definitely-not-a-command-vemanager"); exitStatus(err) != 127 {
		t.Errorf("err = %v, want exit status 127", err)
	}
}

func TestLocalRunsInTheHomeDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("VEMANAGER_REMOTE_TEST", "yes")
	out, err := session(t).Output(`pwd -P; echo "$VEMANAGER_REMOTE_TEST"`)
	want, _ := filepath.EvalSymlinks(dir)
	if err != nil || string(out) != want+"\nyes\n" {
		t.Errorf("output %q, %v; want %q and yes", out, err, want)
	}
}

func TestLocalPassesStdin(t *testing.T) {
	s := session(t)
	stdin, _ := s.StdinPipe()
	stdout, _ := s.StdoutPipe()
	if err := s.Start("cat"); err != nil {
		t.Fatal(err)
	}
	stdin.Write([]byte("hello\n"))
	stdin.Close()
	out, _ := io.ReadAll(stdout)
	if err := s.Wait(); err != nil || string(out) != "hello\n" {
		t.Errorf("cat = %q, %v", out, err)
	}
}

// A command that ignores stdin finishes even though its stdin pipe stays open.
func TestLocalFinishesWithStdinStillOpen(t *testing.T) {
	s := session(t)
	if _, err := s.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Run("true") }()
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
func TestLocalSignalReachesTheWholeCommand(t *testing.T) {
	s := session(t)
	stdout, _ := s.StdoutPipe()
	if err := s.Start("echo started; sleep 30; echo not-reached"); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(stdout)
	if line, _ := reader.ReadString('\n'); line != "started\n" {
		t.Fatalf("first line %q", line)
	}
	start := time.Now()
	if err := s.Signal(SIGTERM); err != nil {
		t.Fatal(err)
	}
	rest := make(chan string, 1)
	go func() { b, _ := io.ReadAll(reader); rest <- string(b) }()
	err := s.Wait()
	if !IsExit(err) {
		t.Errorf("err = %v, want an exit by signal", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("the command took %v to stop", elapsed)
	}
	if strings.Contains(<-rest, "not-reached") {
		t.Error("the command kept running after SIGTERM")
	}
}

// Streaming commands print their shell's PID, and a stop kills that process tree from a second session (shared.go).
func TestLocalStreamingStopByPIDFromASecondSession(t *testing.T) {
	s := session(t)
	stdout, _ := s.StdoutPipe()
	if err := s.Start("echo remanager-pid:$$; sleep 30"); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(stdout)
	line, _ := reader.ReadString('\n')
	go io.Copy(io.Discard, reader)
	pid, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(line), "remanager-pid:"))
	if err != nil {
		t.Fatalf("pid line %q", line)
	}
	if err := session(t).Run("pkill -TERM -P " + strconv.Itoa(pid) + "; kill -TERM " + strconv.Itoa(pid)); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("the killed command reported success")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the command outlived kill -TERM of its PID")
	}
}

func TestLocalSessionsRunConcurrently(t *testing.T) {
	var wg sync.WaitGroup
	start := time.Now()
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, _ := Local().NewSession()
			defer s.Close()
			out, err := s.Output("sleep 1; echo " + strconv.Itoa(i))
			if err != nil || string(out) != strconv.Itoa(i)+"\n" {
				t.Errorf("session %d: %q %v", i, out, err)
			}
		}()
	}
	wg.Wait()
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Errorf("8 one-second sessions took %v; they ran one at a time", elapsed)
	}
}

func TestLocalLargeOutputArrivesWhole(t *testing.T) {
	out, err := session(t).Output("head -c 3000000 /dev/zero | tr '\\0' x")
	if err != nil || len(out) != 3000000 {
		t.Errorf("got %d bytes, %v", len(out), err)
	}
}

func TestLocalFilesReadAndWrite(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	fs, _ := Local().Files()
	defer fs.Close()
	file, err := fs.Create(filepath.Join(dir, "written.txt"))
	if err != nil {
		t.Fatal(err)
	}
	file.Write([]byte("from files"))
	file.Close()
	if data, _ := os.ReadFile(filepath.Join(dir, "written.txt")); string(data) != "from files" {
		t.Errorf("file on disk %q", data)
	}
	os.WriteFile(filepath.Join(dir, "local.txt"), []byte("from disk"), 0o644)
	file, err = fs.Open("local.txt")
	if err != nil {
		t.Fatal("relative paths start in the home directory:", err)
	}
	data, _ := io.ReadAll(file)
	file.Close()
	if string(data) != "from disk" {
		t.Errorf("read %q", data)
	}
	if err := fs.PosixRename("local.txt", "written.txt"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "written.txt")); string(data) != "from disk" {
		t.Errorf("after rename %q", data)
	}
}

func ptySession(t *testing.T) Session {
	t.Helper()
	s := session(t)
	// The same request runOperationCommand makes for a RequiresPTY command.
	if err := s.RequestPty("xterm-256color", 40, 120); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLocalPTYGivesATerminalWithItsSizeAndType(t *testing.T) {
	out, err := ptySession(t).Output(`test -t 0 && test -t 1 && echo tty; stty size; echo "$TERM"`)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.ReplaceAll(string(out), "\r\n", "\n"); got != "tty\n40 120\nxterm-256color\n" {
		t.Errorf("output %q", got)
	}
}

func TestLocalPTYReportsTheExitCode(t *testing.T) {
	if _, err := ptySession(t).Output("echo bye; exit 4"); exitStatus(err) != 4 {
		t.Errorf("err = %v, want exit status 4", err)
	}
}

// xovi's start script leaves xochitl running; the session must end when the script does, not when everything it started has exited.
func TestLocalPTYEndsWhenTheCommandDoesDespiteBackgroundProcesses(t *testing.T) {
	start := time.Now()
	out, err := ptySession(t).Output("sleep 30 & echo started")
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

func TestLocalPTYPassesInputToTheCommand(t *testing.T) {
	s := ptySession(t)
	stdin, _ := s.StdinPipe()
	stdout, _ := s.StdoutPipe()
	out := make(chan string, 1)
	go func() { b, _ := io.ReadAll(stdout); out <- string(b) }()
	if err := s.Start("read answer; echo got-$answer"); err != nil {
		t.Fatal(err)
	}
	stdin.Write([]byte("yes\n"))
	if err := s.Wait(); err != nil {
		t.Fatal(err)
	}
	if got := <-out; !strings.Contains(got, "got-yes") {
		t.Errorf("output %q", got)
	}
}

func TestLocalPTYSignalStopsTheCommand(t *testing.T) {
	s := ptySession(t)
	stdout, _ := s.StdoutPipe()
	if err := s.Start("echo started; sleep 30"); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(stdout)
	if line, _ := reader.ReadString('\n'); !strings.HasPrefix(line, "started") {
		t.Fatalf("first line %q", line)
	}
	go io.Copy(io.Discard, reader)
	s.Signal(SIGTERM)
	done := make(chan error, 1)
	go func() { done <- s.Wait() }()
	select {
	case err := <-done:
		if !IsExit(err) {
			t.Errorf("err = %v, want an exit by signal", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SIGTERM did not stop the command")
	}
}

func TestLocalOneCommandPerSession(t *testing.T) {
	s := session(t)
	if err := s.Start("sleep 1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Start("true"); err == nil {
		t.Error("a second command on the same session was accepted")
	}
}
