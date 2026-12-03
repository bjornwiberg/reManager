# M2: headless backend and the AppLoad protocol

## Build

```sh
scripts/prepare-wails-fork.sh             # once
scripts/remarkable/build-backend.sh       # build/remarkable/backend/entry, linux/arm64, static
scripts/remarkable/build-backend.sh out arm   # armv7, for rM1 and rM2 (M6)
```

The backend is package `main` built with `-tags server,remarkable`:

- `remarkable` swaps the entry point. `main.go` (desktop and mobile) is `!remarkable`, and `main_remarkable.go` takes its place. It also connects the services to the tablet directly (M1; an in-process SSH server until 1.2.2).
- `server` is Wails' server mode, which needs no cgo, so the binary is static (about 17 MB stripped). Nothing serves HTTP: the Wails app is created but never `Run`, as in the integration harness.
- The desktop frontend is not embedded, because only `main.go` embeds `frontend/dist`.

The only change to shared code: `services`, `newServices` and `version` moved unchanged from `main.go` to a new `services.go`, so both entry points share them.

## Process

AppLoad starts `backend/entry <socket>` from the app directory, as a child of xochitl. Since M3 that process is only a relay to a daemon (see [M3](M3-surviving-restarts.md)). The daemon, in `main_remarkable.go`:

1. Creates the Wails app with `appLoadBridge` as its transport, so every event the services emit reaches the bridge in emit order.
2. Starts the services (`ConnectionService.ServiceStartup`, `SupportService.ServiceStartup`), registers the allowed methods with Wails' own bindings, and connects to AppLoad's socket.
3. Connects to the tablet itself (`Connect("localhost", …)`, run locally) in the background. The normal connect events follow (`vellum:ready`, `connect:warnings`, …).
4. Serves messages until AppLoad sends terminate or closes the socket.

## Wire format (AppLoad)

Read from rm-appload's `src/protocol.h`, `src/management.cpp`, `src/library.cpp` and `backends/appload-clients/rust-backend`. Implemented in `internal/appload`.

- An AF_UNIX `SOCK_SEQPACKET` socket at argv[1]. AppLoad listens and accepts one connection, then removes the file.
- A message is two packets: an 8-byte header (`int32` type, `int32` length, native endian), then the UTF-8 body.
- AppLoad always sends the body packet, even an empty one. It reads a body packet only when the length is above 0, so we never send an empty one: AppLoad would read it as a header, get 0 bytes and terminate the app.
- AppLoad's types: `-1` terminate (body `close`, then the socket closes), `-2` a frontend attached, `-3` a frontend left (body = number of frontends now).
- **Packets are at most 64 KiB (`MaxPart`).** AppLoad allows 10 MiB, but Linux refuses (`EMSGSIZE`) a unix SEQPACKET message larger than the sender's send buffer, about 208 KiB by default and never raised by AppLoad. Even with a forced buffer (root and `CAP_NET_ADMIN`), messages of 6 MiB and more fail to allocate (`ENOBUFS`). Measured on Linux 6.12, arm64.
- So a longer message goes out as type `1073741824` (`appload.TypePart`) pieces, cut on UTF-8 boundaries because AppLoad makes each packet a QString on its own. The last piece carries the real type. The receiver concatenates the pieces. **The QML frontend must do the same** (M4).

## Application messages

Payloads are JSON in exactly the shapes the Wails bindings give the desktop frontend: calls go through Wails' `Bindings.Get(...).Call`, results through `json.Marshal`, and events are Wails' `CustomEvent`. So `frontend/bindings/reManager/*.ts` and `models.ts` document every argument and result.

| Type | Direction | Body |
|---|---|---|
| 1 call | frontend → backend | `{"id": 3, "method": "PackagesService.SimulateInstall", "args": [["koreader"], [], "rmpp"]}` |
| 2 result | backend → frontend | `{"id": 3, "result": {...}}` or `{"id": 3, "error": {"message": "...", "cause": ..., "kind": "RuntimeError" \| "TypeError" \| "ReferenceError"}}` |
| 3 event | backend → frontend | `{"name": "op:done", "data": {...}}`: every service event (`op:*`, `connection:*`, `vellum:*`, `metadata:*`, …) plus `backend:hello` |

- **Every call gets a result.** A method with no return value gives `"result": null`. Calls run concurrently, so results can arrive out of order; match them by `id`.
- **Operations** (`InstallPackages`, `RunUpgrade`, `RestartXochitl`, …) take an operation id chosen by the frontend, return `null` at once, and report through `op:output`, `op:progress`, `op:prompt`, `op:hook` and finally `op:done` with that id, as on desktop. Prompts are answered with `OperationsService.RespondToOperation`, and an operation is stopped with `OperationsService.CancelOperation`.
- **`backend:hello`** `{"version": "...", "frontends": n, "operations": n}` is sent on every `-2`. A frontend that attaches after the connect asks for the state again with `ConnectionService.ResendConnectState`, `OperationsService.PendingOperationPrompt` and, since M3, `Backend.Status` and `Backend.LastOperation` (see [M3](M3-surviving-restarts.md)).
- **Allowlist.** Only the v1 methods in `appload_methods_remarkable.go` can be called. Anything else gives a `ReferenceError`. A test fails if a method is allowed without a test case, or if it is missing from `frontend/bindings`.

## Tests (acceptance)

- `go test ./internal/appload/` (macOS, datagram socket pairs) and the same test binary on Linux arm64 in Docker (real SEQPACKET, unprivileged). Covered: empty bodies both ways, system messages, the two-packet layout, the limits, parts cut on rune boundaries and reassembled, a 3 MiB message, EOF on close, and 200 concurrent writers.
- `go test -tags remarkable -run 'Allowed|Refuses|EveryAllowed|ResultsMatch|Wired|ErrorsUse|VoidResult|BridgeOver|BadCall' .`: table-driven over every allowed method. For each method that answers without side effects (22 of them, in demo mode), the bridge's result JSON equals `json.Marshal` of the direct call. Every other allowed method is checked for its argument types. Also covered: the `CallError` shapes, methods outside v1, and a socket round trip with hello, a call, an operation's events and terminate.
- `go test -tags integration -run TestPortBackend .`: **the real cross-compiled `entry` inside the fake tablet**, started by `appload-mock` (`internal/appload/cmd/appload-mock`, which does what AppLoad does on its side). The test plays the frontend: hello, `vellum:ready` after the local connect, device info, installed packages, xochitl status, `RestartXochitl` restarting the fake tablet's xochitl (new pid) with its `op:output` and `op:done`, a refused out-of-scope call, and a clean exit on terminate.
- localssh's tests now also run on Linux arm64. That showed a signal race the macOS runs never hit: 4 runs in 30 left a child alive. Fixed by re-sending to the process group; 100 of 100 pass.

## Deviations from the handover

- **The handover says "map each v1 method to a message type".** I used one call type, with the method name in the payload, plus result and event types. AppLoad's type field is an `int`. A type per method would duplicate the binding names in a second numbering, and calls would still need ids to match results. The allowlist enumerates the v1 methods instead.
- **Messages over 64 KiB are split** (see above). The handover did not foresee this. It follows from Linux, not from AppLoad.

## Found for M3

AppLoad starts the backend with `QProcess` as a child of xochitl, so a xochitl restart kills it. M3 splits `entry` into a relay and a daemon that leaves xochitl's cgroup. See [M3-surviving-restarts.md](M3-surviving-restarts.md). The protocol above is unchanged; the relay passes it through.
