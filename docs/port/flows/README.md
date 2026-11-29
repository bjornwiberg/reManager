# v1 flow command logs

Reference for what the on-device backend must do: for each v1 flow, the service calls the UI makes and every command the tablet receives as a result. Produced by `integration_portflows_test.go` against the Docker fake tablet (`scripts/fake-remarkable`).

| File | Flows |
|---|---|
| `01-connect-and-device.log` | connect probes, device info, xochitl status, OS update status, timezone status and set |
| `02-config.log` | automatic OS updates off and on, restart interface, rescan library, sleep screen status, set and reset |
| `03-mods.log` | list and search, details, favorites and follows, simulate install, install with hashtable rebuild and start prompt, simulate uninstall, uninstall, upgrade candidates, upgrade one, upgrade all, maintenance commands |
| `04-cancel.log` | install of three mods, stopped during the second |

Each flow runs twice: over the tablet's sshd (logs in this directory) and over `internal/localssh` running inside the tablet, as the on-device backend will (logs in `localssh/`). The two sets list the same commands per step, apart from background work.

Re-record (needs Docker and network access for the Vellum index):

```sh
REMANAGER_PORT_FLOWS=$PWD/docs/port/flows go test -tags integration -count=1 -run TestPortFlow .
```

How to read them:

- `internal-sftp` is an SFTP session. The fake tablet does not log which files it reads or writes.
- Each step clears the log first, but background work (status polling, OS checks) can add commands to whichever step is running. Commands that show up in an unrelated step, such as `swupdate -g` or `systemctl is-active update-engine.service`, are that background work.
- Favorites, follows and package details send nothing to the tablet. They are local storage and HTTP.
- `03-mods.log` uses the real Vellum and the live index, so package names (`add-finished-button`, `jq`, `fbinfo`) depend on the day it was recorded.
