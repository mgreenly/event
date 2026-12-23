# event

event records that something happened on the machine it runs on, and hands each event to the agent that owns its type, exactly once. It is a queue and the commands around it, nothing more: it never reads what an event refers to, and it does not know whether an agent acted on an event after taking it.

## Installing it

```sh
curl -fsSL https://raw.githubusercontent.com/mgreenly/event/main/install.sh | sh
```

This installs the newest stable release (Linux and macOS, amd64 and arm64) to `~/.local/bin`. Set `INSTALL_VERSION=vX.Y.Z` to pin a version, or `BINDIR` to change the destination.

## Using it

```sh
event help                          # the help text; --help or -h works anywhere
event types                         # the known types, one per line with a summary
event type file.arrived             # a type's fields and an example
event route default alpha           # send every type without a route to alpha
event route set file.arrived bravo  # send file.arrived events to bravo
event route remove file.arrived     # back to the default
event routes                        # the default, then each route
event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}'
event add --key scan-0001 file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}'
event take bravo                    # hand bravo its waiting events, once
event list                          # every event, waiting and taken
```

`add` takes a type, a source and a JSON body, checks the body against the type, and prints the recorded event as one JSON line. With `--key`, a second add of the same type and key records nothing. `take` prints each event waiting for the agent as one JSON line and marks it taken, so no event is handed out twice. `list` prints every event with its state and changes nothing.

`event help`, `event types` and `event type <name>` are the reference: an agent that has never seen the program learns the queue, the envelope and every type's body by running them.

The queue is a SQLite database at `$XDG_STATE_HOME/event/events.db` (by default `~/.local/state/event/events.db`), created on first use. A fresh queue has no default route and none is compiled in, since agent names belong to the machine, not the program; installation sets one with `event route default <agent>`. Until then an event whose type has no route waits, and `add` says so. An event's agent is looked up when it is taken, not stamped when it is added, so changing a route moves the waiting events with it.

An event has two states only, waiting and taken; there is no "done", because the program cannot know whether an agent acted. Taken events are kept, marked taken, so `list` can show them and `--key` can recognise a repeat. Any number of processes may add at once; a busy queue is retried for up to 10 seconds, and no transaction is held across anything slow, so an add waits milliseconds in practice.

After an add, event wakes the owning agent in the background, in one step: a short headless `claude` session sends one line to the agent's session. The wake-up carries no data; it only tells the agent to run `event take <agent>`. Only an answer beginning with SENT is a confirmed send. Nothing is retried, and add's output and exit code never depend on the wake-up. It may be lost or repeated without harm, because `take` hands each event out once, and an agent that is not running takes its events when it next starts.

event does not list sessions first to see whether the agent is running: `claude agents --json` is refused when Claude Code's agent view is turned off (`"disableAgentView": true`), and the send itself reports a missing agent, since the session then answers that no agent of that name is reachable rather than SENT. An agent that is not running is therefore not told apart from any other unconfirmed send. The cost is one short Haiku session per add while the agent is not running.

## Adding a type

A type is compiled in, since a new type always comes with a new action to design. Add one file, `internal/types/<name>.go` (see `file_arrived.go`), whose `init` calls `register` with one `Type` value: name, summary, description, fields and an example body. No other code changes; rebuild. A body shape never changes once in use, so a changed shape is a new type with a new name. Like all code here, a new type goes through `specs/` first; see `AGENTS.md`.

## Building it

`make build` builds `bin/event` from the checkout, and `make install` installs it with `go install`. It needs Go 1.26 or later and no C toolchain; SQLite is a pure-Go library. The version the binary reports is `Version` in `internal/version/version.go`. `AGENTS.md` says how the program is developed and released.

## Left out

- No writers: nothing that notices a file or a message and runs `event add` is included.
- No instructions for any agent on taking events or acting on them.
- One type, `file.arrived`.
- A burst of adds may send several wake-ups; they are not coalesced.
- The wake-up's real `claude` path has no live test; it is exercised by hand on an installed binary.

## Licence

MIT. See `LICENSE`.
