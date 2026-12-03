//go:build remarkable

package main

// The reMarkable entry point. AppLoad starts it as backend/entry with the path of its socket as the only argument, as a child of xochitl,
// so it dies whenever xochitl restarts, which an install ends with. The work therefore happens in a daemon that leaves xochitl's cgroup:
//
//	entry <appload socket>   relay: starts the daemon if none runs, then passes messages both ways between AppLoad and the daemon
//	entry --daemon           daemon: the services, running its commands on this tablet directly (internal/remote Local), serving any number of relays
//
// The daemon exits on AppLoad's terminate (the frontend closing) when no operation runs, or once it has had no frontend and no operation
// for idleExit. Build with -tags server,remarkable so Wails needs no cgo (scripts/remarkable/build-backend.sh).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/unix"

	"reManager/internal/appload"
	"reManager/internal/detach"
	"reManager/internal/httputil"
	"reManager/internal/storage"
)

// localTabletHost names the tablet in the connection state and logs; the address itself is ignored by dialTablet.
const localTabletHost = "localhost"

// runtimeDir holds the daemon's socket, lock and log. /run is a tmpfs: it outlives xochitl and is empty after a reboot, as the daemon is.
func runtimeDir() string {
	if dir := os.Getenv("VEMANAGER_RUNTIME_DIR"); dir != "" {
		return dir
	}
	return "/run/vemanager"
}

// configDir is veManager's own settings directory, ~/.config/veManager (or under XDG_CONFIG_HOME). Version 1.0.0, still named reManager,
// used ~/.config/reManager; that directory is moved over once, so follows, favourites and the last result are kept.
func configDir() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	dir := filepath.Join(base, "veManager")
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		if fi, err := os.Stat(filepath.Join(base, "reManager")); err == nil && fi.IsDir() {
			if err := os.Rename(filepath.Join(base, "reManager"), dir); err != nil {
				log.Printf("keeping a new settings directory: moving %s failed: %v", filepath.Join(base, "reManager"), err)
			}
		}
	}
	return dir, nil
}

func daemonSocket() string { return filepath.Join(runtimeDir(), "backend.sock") }

// idleExit is how long the daemon stays with no frontend and no operation before it exits.
func idleExit() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("VEMANAGER_IDLE_EXIT")); err == nil && d > 0 {
		return d
	}
	return 15 * time.Minute
}

func main() {
	log.SetPrefix(fmt.Sprintf("vemanager[%d]: ", os.Getpid()))
	httputil.InitProduct("veManager", version)
	if dir, err := configDir(); err == nil {
		storage.SetConfigDir(dir)
	}
	var err error
	switch {
	case len(os.Args) >= 2 && os.Args[1] == "snapshot":
		err = runSnapshotCommand(os.Args[2:])
	case len(os.Args) == 2 && os.Args[1] == "--daemon":
		err = runDaemon()
	case len(os.Args) == 2:
		err = runRelay(os.Args[1])
	default:
		fmt.Fprintln(os.Stderr, "usage: entry <appload socket> | entry --daemon")
		os.Exit(2)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// runRelay connects AppLoad's socket to the daemon, starting the daemon first if it does not answer.
func runRelay(apploadSocket string) error {
	daemon, err := connectDaemon()
	if err != nil {
		return err
	}
	defer daemon.Close()
	frontend, err := appload.Dial(apploadSocket)
	if err != nil {
		return fmt.Errorf("connect to AppLoad at %s: %w", apploadSocket, err)
	}
	defer frontend.Close()
	return relay(frontend, daemon)
}

// relay passes messages both ways until either side ends. AppLoad's terminate is passed on before the relay exits.
func relay(frontend, daemon *appload.Conn) error {
	daemonDone := make(chan error, 1)
	go func() {
		for {
			msg, err := daemon.Read()
			if err != nil {
				daemonDone <- err
				// The daemon is gone: closing AppLoad's socket makes AppLoad unload the frontend rather than leave it waiting.
				frontend.Close()
				return
			}
			if err := frontend.Write(msg); err != nil {
				daemonDone <- err
				return
			}
		}
	}()
	for {
		msg, err := frontend.Read()
		if err != nil {
			select {
			case derr := <-daemonDone:
				return fmt.Errorf("the backend daemon went away: %w", derr)
			default:
			}
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if err := daemon.Write(msg); err != nil {
			return fmt.Errorf("the backend daemon went away: %w", err)
		}
		if msg.Type == appload.TypeTerminate {
			return nil
		}
	}
}

func connectDaemon() (*appload.Conn, error) {
	if conn, err := appload.Dial(daemonSocket()); err == nil {
		return conn, nil
	}
	if err := os.MkdirAll(runtimeDir(), 0o700); err != nil {
		return nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if _, err := detach.Start(self, []string{"--daemon"}, filepath.Join(runtimeDir(), "backend.log")); err != nil {
		return nil, fmt.Errorf("start the backend daemon: %w", err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		conn, err := appload.Dial(daemonSocket())
		if err == nil {
			return conn, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("the backend daemon did not come up: %w (see %s)", err, filepath.Join(runtimeDir(), "backend.log"))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func runDaemon() error {
	// First, before anything can be killed with xochitl.
	if left, err := detach.LeaveServiceCgroup(); err != nil {
		log.Printf("could not leave xochitl's cgroup, so a xochitl restart will stop the backend: %v", err)
	} else {
		log.Printf("left %d cgroup hierarchies", left)
	}
	if err := os.MkdirAll(runtimeDir(), 0o700); err != nil {
		return err
	}
	// One daemon at a time: two relays starting at once both start one, and the second leaves here.
	lock, err := os.OpenFile(filepath.Join(runtimeDir(), "backend.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		log.Printf("another backend daemon is running")
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	stateDir := ""
	if dir, err := storage.GetConfigDir(); err == nil {
		stateDir = dir
	}
	bridge := newAppLoadBridge(ctx, stateDir)
	app := application.New(application.Options{Name: "veManager", Transport: bridge})
	c := &core{wails: app}
	s := newServices(c)
	if err := s.connection.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		return err
	}
	defer s.connection.ServiceShutdown()
	if err := s.support.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		return err
	}
	if err := bridge.bind(s); err != nil {
		return err
	}

	listener, err := appload.ListenPersistent(daemonSocket())
	if err != nil {
		return fmt.Errorf("listen on %s: %w", daemonSocket(), err)
	}
	defer listener.Close()
	log.Printf("backend daemon %s listening on %s", version, daemonSocket())

	go connectLocally(s.connection)
	go bridge.watchStalls(ctx, stallLimit())
	go keepAwakeWhileBusy(ctx, s.os, func() bool { return bridge.operationsRunning() > 0 },
		func() bool { return s.system.GetSettings().PreventSleep }, 5*time.Second)

	stop := make(chan string, 1)
	requestStop := func(why string) {
		select {
		case stop <- why:
		default:
		}
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				requestStop("listener: " + err.Error())
				return
			}
			go func() {
				defer conn.Close()
				// A frontend connection that fails must not take the daemon, and an apply it runs, with it. Seen in the fake tablet's
				// tests as a nil dereference while logging a relay error during a xochitl restart (also in 1.1.1); written with fmt, not log.
				defer func() {
					if r := recover(); r != nil {
						fmt.Fprintf(os.Stderr, "vemanager: recovered in a frontend connection: %v\n%s\n", r, debug.Stack())
					}
				}()
				terminated, err := bridge.serve(conn)
				switch {
				case terminated && bridge.operationsRunning() == 0:
					requestStop("the frontend closed")
				case terminated:
					log.Printf("the frontend closed while %d operations run; staying until they finish", bridge.operationsRunning())
				case err != nil && !errors.Is(err, io.EOF):
					log.Printf("relay: %v", err)
				}
			}()
		}
	}()
	go func() {
		idle := idleExit()
		tick := time.NewTicker(min(idle/4, time.Minute))
		defer tick.Stop()
		for range tick.C {
			if bridge.idleFor(idle) {
				requestStop(fmt.Sprintf("no frontend and no operation for %v", idle))
				return
			}
		}
	}()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	go func() { requestStop("signal " + (<-signals).String()) }()

	log.Printf("backend daemon exiting: %s", <-stop)
	return nil
}

// connectLocally runs reManager's normal connect, which probes the device, checks Vellum and loads the catalog, against this tablet.
// Its events reach any frontend already attached; one that attaches later asks with ConnectionService.ResendConnectState.
func connectLocally(connection *ConnectionService) {
	result := connection.Connect(localTabletHost, "local")
	if !result.Success {
		log.Printf("local connect failed: %s (%s)", result.Message, result.Code)
	}
}
