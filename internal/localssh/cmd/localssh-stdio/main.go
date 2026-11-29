//go:build linux || darwin

// Command localssh-stdio serves one localssh connection over stdin and stdout.
//
// It is a test and debugging helper: the integration tests run it inside the fake tablet through `docker exec -i`, so reManager's real client
// talks to localssh running on the "tablet", as the on-device backend will. It must never be exposed on a network socket, because localssh
// accepts any credentials.
//
// LOCALSSH_LOG, when set, appends each request to that file in the fake tablet's command log format (time, tab, command), with SFTP sessions
// as "internal-sftp", so the flow logs of both transports compare line for line.
package main

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"reManager/internal/localssh"
)

func main() {
	server := &localssh.Server{Shell: "/bin/sh"}
	if path := os.Getenv("LOCALSSH_LOG"); path != "" {
		server.CommandLog = &fakeTabletLog{path: path}
	}
	if err := server.ServeConn(stdioConn{}); err != nil {
		fmt.Fprintln(os.Stderr, "localssh-stdio:", err)
		os.Exit(1)
	}
}

// fakeTabletLog rewrites localssh's "kind<TAB>text" lines into scripts/fake-remarkable/log-command.sh's format.
type fakeTabletLog struct {
	path    string
	mu      sync.Mutex
	pending bytes.Buffer
}

func (l *fakeTabletLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pending.Write(p)
	for {
		line, err := l.pending.ReadString('\n')
		if err != nil {
			l.pending.WriteString(line)
			return len(p), nil
		}
		kind, text, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		if kind == "subsystem" && text == "sftp" {
			text = "internal-sftp"
		}
		// Opened per line, as the fake tablet's log is truncated between steps.
		if f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			fmt.Fprintf(f, "%s\t%s\n", time.Now().Format("15:04:05"), text)
			f.Close()
		}
	}
}

type stdioConn struct{}

func (stdioConn) Read(p []byte) (int, error)       { return os.Stdin.Read(p) }
func (stdioConn) Write(p []byte) (int, error)      { return os.Stdout.Write(p) }
func (stdioConn) Close() error                     { os.Stdin.Close(); return os.Stdout.Close() }
func (stdioConn) LocalAddr() net.Addr              { return stdioAddr{} }
func (stdioConn) RemoteAddr() net.Addr             { return stdioAddr{} }
func (stdioConn) SetDeadline(time.Time) error      { return nil }
func (stdioConn) SetReadDeadline(time.Time) error  { return nil }
func (stdioConn) SetWriteDeadline(time.Time) error { return nil }

type stdioAddr struct{}

func (stdioAddr) Network() string { return "stdio" }
func (stdioAddr) String() string  { return "stdio" }
