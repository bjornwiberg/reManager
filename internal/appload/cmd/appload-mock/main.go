//go:build linux

// Command appload-mock stands in for AppLoad when testing a backend: it listens on a SOCK_SEQPACKET socket, starts the backend with the
// socket's path as argv[1] as AppLoad does, and relays messages as JSON lines, {"type": n, "contents": "..."}, between stdio and the backend.
// When stdin ends it sends AppLoad's terminate message, waits for the backend to exit, and exits with its status.
//
//	appload-mock <backend> [args...]
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"reManager/internal/appload"
)

type line struct {
	Type     int32  `json:"type"`
	Contents string `json:"contents"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: appload-mock <backend> [args...]")
		os.Exit(2)
	}
	socketPath := filepath.Join(os.TempDir(), fmt.Sprintf("appload-mock-%d.sock", os.Getpid()))
	listener, err := appload.Listen(socketPath)
	if err != nil {
		fail(err)
	}
	backend := exec.Command(os.Args[1], append([]string{socketPath}, os.Args[2:]...)...)
	backend.Stdout = os.Stderr
	backend.Stderr = os.Stderr
	if err := backend.Start(); err != nil {
		fail(err)
	}
	conn, err := listener.Accept()
	if err != nil {
		fail(err)
	}
	listener.Close()

	var out sync.Mutex
	encoder := json.NewEncoder(os.Stdout)
	go func() {
		for {
			msg, err := conn.Read()
			if err != nil {
				return
			}
			out.Lock()
			encoder.Encode(line{Type: msg.Type, Contents: msg.Contents})
			out.Unlock()
		}
	}()

	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 1<<20), appload.MaxAssembled)
	for scanner.Scan() {
		var l line
		if err := json.Unmarshal(scanner.Bytes(), &l); err != nil {
			fmt.Fprintln(os.Stderr, "appload-mock: bad line:", err)
			continue
		}
		if err := conn.Write(appload.Message{Type: l.Type, Contents: l.Contents}); err != nil {
			fail(err)
		}
	}
	conn.Write(appload.Message{Type: appload.TypeTerminate, Contents: "close"})
	done := make(chan error, 1)
	go func() { done <- backend.Wait() }()
	select {
	case err := <-done:
		conn.Close()
		if err != nil {
			fail(err)
		}
	case <-time.After(10 * time.Second):
		backend.Process.Kill()
		fail(fmt.Errorf("the backend did not exit within 10 s of terminate"))
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "appload-mock:", err)
	os.Exit(1)
}
