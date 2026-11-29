# M3: surviving a xochitl restart

## Problem

AppLoad lives inside xochitl and starts a backend with `QProcess`, so the backend is xochitl's child and sits in `xochitl.service`'s cgroup. systemd stops a service by killing its whole cgroup (`KillMode=control-group`, the default), and a new session or a double fork does not leave a cgroup. Every xochitl restart would kill the backend, including the restart an install ends with ("restarts xochitl once at the end") and the one `Start with mods` does.

## Design

```
AppLoad (in xochitl) ──SEQPACKET──▶ entry <socket>   relay, in xochitl's cgroup, dies with it
                                        │
                                        └──SEQPACKET /run/remanager/backend.sock──▶ entry --daemon
                                                                                   left the cgroup; services, localssh,
                                                                                   operations, last result on disk
```

- **Relay** (`entry <socket>`, what AppLoad starts). It dials `/run/remanager/backend.sock`, and if nothing answers it starts `entry --daemon` in a new session (`internal/detach.Start`, output to `/run/remanager/backend.log`) and waits up to 20 s for the socket. It then passes messages both ways unchanged, AppLoad's system messages included, and exits on AppLoad's terminate or EOF. If the daemon goes away, it closes AppLoad's socket so AppLoad unloads the frontend.
- **Daemon** (`entry --daemon`). The first thing it does is leave every cgroup hierarchy it is below the root of (`internal/detach.LeaveServiceCgroup`): it parses `/proc/self/cgroup` and `/proc/self/mountinfo` and writes its pid to each hierarchy root's `cgroup.procs`, for cgroup v2 and for v1 (systemd's `name=systemd` hierarchy and the controllers). Then it takes `flock` on `backend.lock`, so there is one daemon at a time (two relays starting together both start one, and the second leaves). It then starts the services as in M2 and serves any number of relays.
- **One bridge, many relays.** Events go to every attached relay, and a result goes only to the relay whose call it answers. `/run` is a tmpfs: it survives xochitl and is empty after a reboot, as the daemon is.
- **When the daemon exits:**
  - on AppLoad's terminate with no operation running (the frontend's Close; per the handover, `unloading()` calls `terminate()` only when no operation runs);
  - after 15 minutes with no relay and no operation (`REMANAGER_IDLE_EXIT` overrides it, for tests);
  - on SIGTERM.

  A terminate while an operation runs is logged and ignored ("Close, keep installing").

## Operation state

The bridge follows every operation from its call (methods in `operationMethods`, whose first argument is the operation id) and its `op:*` events:

- **`Backend.Status`** returns `{version, frontends, operations: [...]}`. For each running operation: id, method and arguments, start time, the last 32 KiB of output, the last `op:progress`, and the pending `op:prompt` (cleared when `RespondToOperation` answers it). A frontend that attaches mid-operation shows this, then keeps following the live events.
- **`Backend.LastOperation`** returns the last finished operation, the same fields plus `finishedAt` and `result` (the `op:done` data), or `null`. It is written to `<config dir>/appload-last-operation.json` (`storage.GetConfigDir()`, so `/home/root/.config/reManager/` on the tablet, beside reManager's other stores). The write goes through a temporary file and a rename, and the file is read back when a daemon starts, so it survives a daemon restart too.
- **`Backend.ClearLastOperation`** forgets it, once the frontend has shown it.
- **`backend:hello`** now also carries `operations`, the number running, so a frontend knows straight away to ask for the status.

These three are answered by the bridge, not a service, and are listed in `backendMethods`, not `appLoadMethods`.

## The fake tablet now kills xochitl's cgroup

`scripts/fake-remarkable/systemctl` starts the fake xochitl in `/sys/fs/cgroup/xochitl.service` (the container is privileged and has cgroup v2). Stopping xochitl now does what systemd does: `SIGTERM` to every member of the cgroup, then `cgroup.kill` for whatever is left after 5 s. On a host without a writable cgroup2 it falls back to the old behaviour. The only process in that cgroup in the other tests is xochitl itself, so they are unaffected (full suite below).

## Tests (acceptance)

- `go test ./internal/detach/`: cgroup v2, cgroup v1 (systemd plus controllers), already at the root, and bind mounts of a subtree ignored.
- `go test -tags remarkable .`: events to every relay and results only to the caller, terminate told apart from a dropped connection, operation tracking (status, prompt, hello count, done, the last operation in memory, on disk, read back by a new bridge, and cleared), the output tail bounded, a refused call not tracked, and the idle rule.
- `go test -tags integration -run TestPortBackend .`, against the fake tablet with the real binaries:
  - **`TestPortBackendSurvivesXochitlRestart`.** `appload-mock` runs inside `xochitl.service`, as AppLoad does. The daemon is checked to be in the root cgroup. Then:
    1. `RestartXochitl` kills the session (appload-mock and relay) before `op:done` can reach it. The daemon survives with the same pid, and the next session reads the result from `Backend.LastOperation`.
    2. An install of three mods is cut off by a xochitl restart after the first one. The next session finds it in `Backend.Status`, receives its `op:done`, and the mods are installed and the result is on disk.
    3. Closing the frontend then stops the daemon.
  - **`TestPortBackendStaysForARunningOperation`** ("Close, keep installing"): terminate during an install leaves the daemon running. The install completes, then the daemon idles out.
- The full integration suite after the fake's change: see the commit message.

## Not verified without a real tablet

- That `/sys/fs/cgroup` on the Paper Pro is writable by the backend (root, as xochitl runs) and laid out as parsed. If the move fails, the daemon logs `could not leave xochitl's cgroup, so a xochitl restart will stop the backend`, which is the first thing to check in `/run/remanager/backend.log` in the M5 smoke test.
- How AppLoad behaves when the relay exits on its own. Per `management.cpp` it then terminates the app's UI, which is what we want when the daemon is gone.
