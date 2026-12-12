# event

event records that something happened on the machine it runs on, and hands each event to the agent that owns its type, exactly once. It is a queue and the commands around it, nothing more: it never reads what an event refers to, and it does not know whether an agent acted on an event after taking it.

## Installing it

```sh
curl -fsSL https://raw.githubusercontent.com/mgreenly/event/main/install.sh | sh
```

This installs the newest stable release (Linux and macOS, amd64 and arm64) to `~/.local/bin`. Set `INSTALL_VERSION=vX.Y.Z` to pin a version, or `BINDIR` to change the destination.

## Using it

```sh
event --help
```

## Building it

`make build` builds `bin/event` from the checkout. `AGENTS.md` says how the program is developed and released.

## Licence

MIT. See `LICENSE`.
