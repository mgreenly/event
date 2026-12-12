# Stories — types

Asking which event types exist and what each one's body holds. Types are compiled into the program; exactly one exists, `file.arrived`: a file arrived at a path on this machine. Its body has `path` (a string, required, non-empty) and `label` (a string, optional), and no other fields; the program never checks that the path exists. A body shape never changes once in use; a changed shape is a new type name. `event types` and `event type` never touch the queue, so they work where no queue exists. Usage errors follow the bootstrap frame: exit 2, the diagnostic on stderr, nothing changed.

## An agent lists the known types

The output is one line per known type, sorted by name: the type name, a tab, and its one-line summary. The summary is copy, not contract; the line below is illustrative, with `<TAB>` standing for the tab character.

Command:

```
$ event types
```

Output:

```
file.arrived<TAB>a file arrived at a path on this machine
```

Exits 0. The text is on stdout; stderr is empty.

Preconditions:

- `bin/event` exists, built with `make build`.

Postconditions:

- Nothing has changed. The queue was not touched; if the database did not exist, it still does not.

## An agent reads the description of a type

An agent about to record an event reads what the type means and what its body must hold.

Command:

```
$ event type file.arrived
```

Output: the type's full description. It is copy, not contract; it consists of what the type means; each body field with its name, JSON kind, whether it is required or optional, and what it means (`path`, a required non-empty string; `label`, an optional string); an example body; and an example `event add` command line.

Exits 0. The text is on stdout; stderr is empty.

Preconditions:

- `bin/event` exists, built with `make build`.

Postconditions:

- Nothing has changed. The queue was not touched.

## An agent asks for a type that does not exist

Command:

```
$ event type file.deleted
```

Output:

```
event: unknown type 'file.deleted'

see 'event types' for the known types
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- `bin/event` exists, built with `make build`.

Postconditions:

- Nothing has changed.

## An agent asks for a type without naming one

Command:

```
$ event type
```

Output:

```
event: missing <name> for 'type'

see 'event help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- `bin/event` exists, built with `make build`.

Postconditions:

- Nothing has changed.
