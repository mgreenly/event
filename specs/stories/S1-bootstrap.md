# Stories — bootstrap

Running the tool at all: help, version, mistakes on the command line, and where the queue lives. Every later group adds a command to this frame. The queue is one SQLite database file at `$XDG_STATE_HOME/event/events.db`; when `XDG_STATE_HOME` is unset, empty, or not an absolute path, it is `$HOME/.local/state/event/events.db`. Every command that reads or writes the queue (`add`, `take`, `list`, `routes`, `route ...`) creates the directory (mode 0700) and the database (mode 0600) when they are absent, and a queue that does not exist yet is an empty queue; `--version`, `help`, `types` and `type` never touch the queue. Any number of processes may use the queue at once; a process that finds it busy retries until it gets in, and if it is still busy after 10 seconds it gives up with exit 1 and `event: the queue stayed busy for 10s` on stderr, having changed nothing. stdout carries the product and stderr carries diagnostics; a diagnostic's first line begins `event: `, and any detail follows one empty line later, with another program's output quoted line by line behind `> `. Exit 0 is success, 1 means the command was well-formed but could not be done, and 2 means the command line is wrong; on exit 2 nothing has changed. Options come before positional arguments. Every command checks the command line first (unknown option, missing or extra arguments), then the type, then names (agent, source), then the body. In the examples the user's home is `/home/op`.

## An operator asks for help

Help is the program's only documentation. Every form prints the same text.

Command:

```
$ event help
```

```
$ event --help
```

```
$ event -h
```

```
$ event
```

Output: the help text. It is copy, not contract; it explains what the program is and that it is the only documentation, the queue and where it lives, the event envelope, every command with its grammar, how `add` behaves (validation, keys, the wake-up), how `take` behaves (exactly once, routes looked up at take time, the default route), the exit codes, and that `event types` and `event type <name>` describe the types.

Exits 0. The text is on stdout; stderr is empty.

Preconditions:

- `bin/event` exists, built with `make build`.

Postconditions:

- Nothing has changed. The queue was not touched; if the database did not exist, it still does not.

## An operator asks for help on another command's line

`--help` or `-h` anywhere on a command line prints the same help as `event help` and does nothing else. The rest of the line is not carried out or checked.

Command:

```
$ event add --help
```

```
$ event take alpha -h
```

Output: the same help text as `event help`.

Exits 0. The text is on stdout; stderr is empty.

Preconditions:

- `bin/event` exists, built with `make build`.

Postconditions:

- Nothing has changed. No event was recorded or taken, and the queue was not touched.

## An operator asks which version they have

The program prints the version it declares, in the shape `v<major>.<minor>.<patch>`, and a newline, nothing else. There is no `version` subcommand. The line below is illustrative.

Command:

```
$ event --version
```

Output:

```
v0.1.0
```

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- `bin/event` exists, built with `make build`.

Postconditions:

- Nothing has changed. The queue was not touched.

## An operator mistypes a command

Command:

```
$ event bogus
```

Output:

```
event: unknown command 'bogus'

see 'event help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- `bin/event` exists, built with `make build`.

Postconditions:

- Nothing has changed.

## An operator gives an option the program does not know

Command:

```
$ event --bogus
```

Output:

```
event: unknown option '--bogus'

see 'event help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- `bin/event` exists, built with `make build`.

Postconditions:

- Nothing has changed.

## An operator uses the queue for the first time

The first command that reads or writes the queue creates it in the default place under the home directory. Here `event list` finds an empty queue and prints nothing.

Command:

```
$ event list
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- `bin/event` exists, built with `make build`.
- `HOME` is `/home/op`; `XDG_STATE_HOME` is unset.
- `/home/op/.local/state/event` does not exist.

Postconditions:

- The directory `/home/op/.local/state/event` exists with mode 0700.
- The database `/home/op/.local/state/event/events.db` exists with mode 0600 and holds no events, no routes and no default route.

## An operator keeps the queue under XDG_STATE_HOME

When `XDG_STATE_HOME` is an absolute path, the queue lives under it instead of under the home directory. A relative `XDG_STATE_HOME` is ignored as if unset.

Command:

```
$ event list
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- `bin/event` exists, built with `make build`.
- `HOME` is `/home/op`; `XDG_STATE_HOME` is `/home/op/state`.
- `/home/op/state/event` does not exist.

Postconditions:

- The database `/home/op/state/event/events.db` exists with mode 0600, in a directory `/home/op/state/event` with mode 0700.
- Nothing was created under `/home/op/.local/state`.

## An operator runs a queue command with no state directory

Neither variable gives the program a place for the queue.

Command:

```
$ event list
```

Output:

```
event: no state directory: set XDG_STATE_HOME or HOME
```

Exits 1. The line is on stderr; stdout is empty.

Preconditions:

- `bin/event` exists, built with `make build`.
- `XDG_STATE_HOME` is unset, empty, or not an absolute path.
- `HOME` is unset or empty.

Postconditions:

- Nothing has changed. No directory or database was created.

## An operator runs a queue command where the queue cannot be opened

The database cannot be opened or created, for example because its directory is not writable. The first line names the path; the detail quotes the underlying error, which varies with the cause.

Command:

```
$ event list
```

Output:

```
event: cannot open the queue at /home/op/.local/state/event/events.db

> <the underlying error>
```

Exits 1. The text is on stderr; stdout is empty.

Preconditions:

- `bin/event` exists, built with `make build`.
- `HOME` is `/home/op`; `XDG_STATE_HOME` is unset.
- `/home/op/.local/state/event` exists and is not writable by the user; `events.db` does not exist in it.

Postconditions:

- Nothing has changed. No database was created.
