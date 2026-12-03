# M1: local execution on the tablet

> **Replaced in 1.2.2.** The in-process SSH server below is gone. The services now reach the tablet through `internal/remote`: an SSH client from another machine, or, on the tablet, `remote.Local`, which runs each command as a local process (`/bin/sh -c`, its own process group, a pty on request, the same signal handling) and reads and writes files directly. Features that only exist when another machine drives the tablet (file transfer, the terminal, OS images, the download proxy) use SSH and answer "not available" on the tablet, where they are never offered. Vellum's review asked why an in-process SSH server was needed when the tablet already has SSH; it was not, only convenient for the port. What follows is the 1.0 design, kept for the record.

## Decision

The handover planned a `LocalExecutor` behind `internal/executor.CommandExecutor`. M0 showed that interface only covers `internal/vellum` and `internal/installer`. Every service uses `*ssh.Client` and SFTP directly through `core` (see [M0-baseline.md](M0-baseline.md)).

So the tablet keeps SSH as the protocol and drops the network. `internal/localssh` is an SSH server inside the backend process. Under the `remarkable` build tag, `dialTablet` returns a connected unix socket pair to it, not a TCP connection. `core`, every service and the vellum client run unchanged. Björn chose this design on 2026-11-29, over a transport interface in `core` (13 shared files) and over the original `CommandExecutor` plan (does not cover the services).

## What changed

| File | Change |
|---|---|
| `internal/localssh/server.go` | New. SSH server supporting exec through `/bin/sh -c`, the `sftp` subsystem from the local filesystem (`pkg/sftp`, already a dependency), `pty-req` and `window-change`, signals, and exit status or exit signal. Refuses `shell`, `env` and forwarding. |
| `internal/localssh/pty*.go` | New. PTY allocation on Linux (the tablet) and macOS (tests) with `golang.org/x/sys/unix`, already a direct dependency. No new dependencies. |
| `internal/localssh/cmd/localssh-stdio` | New. Test and debug helper that serves one connection over stdin and stdout. |
| `connectionservice_dial_remarkable.go` | New, `remarkable` tag. `dialTablet` returns `localTablet.Dial()` and ignores the address. |
| `connectionservice_dial_linux.go`, `connectionservice_dial_other.go` | Build constraint only: `&& !remarkable`. Without the tag, nothing changes. |
| `integration_portflows_test.go` | Each v1 flow runs over both `sshd` and `localssh`. |

## Behaviour that matches sshd, and why it matters

- **Process groups and signals.** A command without a PTY runs in its own process group. A `signal` request goes to the shell first and then to the group. Signalling only the group lost a race in 6 of 30 runs: the child died first, and the shell reaped it and carried on to its next command. Signalling the shell first fixed it (0 of 50).
- **Stop by PID still works.** Streaming commands print `remanager-pid:$$`, and a stop kills that process tree from a second session (`shared.go`, `signalProcessTreeScript`). The cancel flow passes over localssh, and its log shows the `/proc` tree kill.
- **PTY.** `xovi-extensions` `start`, `stock` and `debug` set `RequiresTerminal` (`internal/vellum/maintenance_commands.go`). I wrongly said at first that no v1 command needs a PTY. With a PTY, the session ends when the command exits, even if it left processes running (xochitl). Output from those processes is drained for up to 1 s (`ptyDrain`), then the terminal is closed, as sshd does.
- **Stdin.** Without a PTY, stdin goes through a pipe the server copies in the background, so a client that keeps its stdin open (`StdinPipe`) cannot hold `Wait` open.
- **Not `net.Pipe`.** Both sides of an SSH handshake write their version line before reading, and `net.Pipe` is unbuffered, so it deadlocks. A unix socket pair is buffered and supports deadlines, which the connection service sets.

## Security

The server accepts any password or key, which is safe only because it never listens. The only way in is `Server.Dial()` inside the backend process, or `ServeConn` on a connection the caller provides. `localssh-stdio` must never be bound to a socket.

## Tests (acceptance)

- `go test ./internal/localssh/`: 20 tests. Stdout and stderr, exit codes, 127, working directory and environment, stdin with EOF and stdin left open, signals reaching the whole command, stop by PID from a second session, 8 concurrent sessions, 3 MB output, SFTP read and write, PTY (is a terminal, size, `TERM`, exit code, input, signal, background processes), shell refused, one command per session, command log, deadlines. Passes 5 times in a row under `-race`.
- `go test -tags integration -run TestPortFlow .`: every v1 flow over `sshd` and over `localssh` running inside the fake tablet (through `docker exec -i`), with the real app stack. All 8 pass.
- `go test ./...`: 330 passed, also with `-tags remarkable`.
- Full integration suite (`go test -tags integration .`): 171 passed, 3 skipped, 4 failed. These are the same four environment failures as the M0 baseline. The 4 extra passes are the flow tests.

The cassette tests (`integration_recorded_*`) exercise the client side of SSH, which is unchanged, so they still apply as they are. localssh is the server side. Its equivalent of the cassettes is the flow suite against the fake tablet, which compares the same flows over both transports.

## Known differences from the tablet's sshd

- Commands get the backend's environment plus `HOME`, not a login environment. reManager exports its own `PATH` in every command (`executor.WithDevicePath`), and the commands that skip that set `PATH` themselves.
- `env` requests are refused. reManager sends none.
- Over localssh, the flow logs pick up keep-awake pen pokes (`osservice.go:765`) because those runs take longer. That is background work, not a difference in the flows.
