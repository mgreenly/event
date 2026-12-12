# Stories — add

Recording that something happened. A writer, any program on the machine that notices something, runs `event add [--key <text>] <type> <source> <body>`: `<type>` is a known type, `<source>` names the writer (one or more letters, digits, `.`, `_` or `-`), and `<body>` is the event's JSON object given as one argument. Options come before the arguments. The checks run in order, the command line (options, missing and extra arguments), then the type, then the source, then the body, and the first failure is the one reported; a rejected add records nothing and exits 2. A recorded event is waiting, and add prints its envelope on stdout as one compact JSON line, fields in the order `id`, `type`, `source`, `time`, `body`: `id` is an integer the queue assigns, ascending, starting at 1, `time` is the moment the queue recorded it in RFC 3339 UTC to the second, and `body` is the writer's object re-written compactly with its fields in the order the writer gave them. The key is not part of the envelope, and it belongs to its type: the same key under a different type is a different event. The program never opens or checks the path a body names. After recording a new event, add starts a wake-up for the agent the event routes to now and exits without waiting for it; the wake-up group describes it. Every add opens the queue as the bootstrap group describes.

## A writer records a file that arrived

`file.arrived` says a file arrived at a path on this machine. Its body has `path`, a non-empty string, and may have `label`, a string.

Command:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf","label":"invoice"}'
```

Output:

```
{"id":1,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:30:00Z","body":{"path":"/data/inbox/scan-0001.pdf","label":"invoice"}}
```

The `time` is the moment of the add; the one shown is an example.

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- The queue holds no events.
- `file.arrived` routes to `alpha`.

Postconditions:

- Event 1 is in the queue, waiting, with the type, source, time and body shown.
- A wake-up for `alpha` was started.

## A writer records a file without a label

`label` is optional; a body without it is recorded as given.

Command:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0002.pdf"}'
```

Output:

```
{"id":2,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:30:04Z","body":{"path":"/data/inbox/scan-0002.pdf"}}
```

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- The queue holds only event 1.
- `file.arrived` routes to `alpha`.

Postconditions:

- Event 2 is in the queue, waiting, its body holding only `path`.

## A writer's body is re-written compactly in the writer's order

The body is stored and printed compactly, without the writer's spacing, and its fields keep the order the writer gave them.

Command:

```
$ event add file.arrived scanner '{ "label": "invoice", "path": "/data/inbox/scan-0003.pdf" }'
```

Output:

```
{"id":3,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:30:09Z","body":{"label":"invoice","path":"/data/inbox/scan-0003.pdf"}}
```

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- The queue holds only events 1 and 2.
- `file.arrived` routes to `alpha`.

Postconditions:

- Event 3 is in the queue, waiting.

## A writer records an event with a key

A key is opaque text the writer chooses so that noticing the same thing twice records it once: the path and the time the file arrived, for example, or a message id. The program does not interpret it.

Command:

```
$ event add --key '/data/inbox/scan-0004.pdf@2026-01-05T09:31:00Z' file.arrived scanner '{"path":"/data/inbox/scan-0004.pdf"}'
```

Options:

- `--key <text>`: records the event under that key for its type. If an event of the same type was already added with the same key, the add does nothing.

Output:

```
{"id":4,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:31:02Z","body":{"path":"/data/inbox/scan-0004.pdf"}}
```

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- The queue holds only events 1 to 3.
- No `file.arrived` event was added with that key.
- `file.arrived` routes to `alpha`.

Postconditions:

- Event 4 is in the queue, waiting, recorded under the key.
- A wake-up for `alpha` was started.

## A writer adds the same key again

An event of the same type with the same key was already added, so the add does nothing and succeeds. It does not matter whether the earlier event is still waiting or was taken.

Command:

```
$ event add --key '/data/inbox/scan-0004.pdf@2026-01-05T09:31:00Z' file.arrived scanner '{"path":"/data/inbox/scan-0004.pdf"}'
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- Event 4, of type `file.arrived`, was added with that key; it is waiting or taken.

Postconditions:

- No event was recorded; the queue is as it was.
- No wake-up was started.

## A writer adds the same key with a different source and body

The key alone decides: a repeated key under the same type does nothing even when the source or the body differ from the first add.

Command:

```
$ event add --key '/data/inbox/scan-0004.pdf@2026-01-05T09:31:00Z' file.arrived downloads '{"path":"/data/inbox/other.pdf","label":"receipt"}'
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- Event 4, of type `file.arrived`, source `scanner`, was added with that key.

Postconditions:

- No event was recorded; event 4 is unchanged.
- No wake-up was started.

## A writer adds without a key after a keyed add

A key is checked only against events added with a key. Events without a key are never duplicates, of each other or of a keyed event, so the same body added twice without a key is recorded twice.

Command:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0004.pdf"}'
```

Output:

```
{"id":5,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:31:20Z","body":{"path":"/data/inbox/scan-0004.pdf"}}
```

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- The queue holds only events 1 to 4.
- Event 4, with the same body, was added with a key.

Postconditions:

- Event 5 is in the queue, waiting, with no key.

## A writer adds an event that no agent owns

With no route for the type and no default route, the event is still recorded and waits until a route or a default is set; add warns about it. No wake-up is started, because no agent owns the event.

Command:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}'
```

Output:

```
{"id":1,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:30:00Z","body":{"path":"/data/inbox/scan-0001.pdf"}}
event: no route for 'file.arrived' and no default route; the event waits until one is set
```

Exits 0. The envelope is on stdout; the `event:` line is on stderr.

Preconditions:

- The queue holds no events.
- `file.arrived` has no route and no default route is set.

Postconditions:

- Event 1 is in the queue, waiting.
- No wake-up was started.

## Several writers add at the same moment

Any number of processes may add at once. Each event lands exactly once, with its own id; none is lost and none is recorded twice. An add that finds the queue busy waits its turn, in practice for milliseconds.

Command, run by several writers at the same moment:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}'
```

```
$ event add file.arrived downloads '{"path":"/data/inbox/report.pdf"}'
```

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0002.pdf"}'
```

Output: each writer gets its own event's envelope, one line. The ids are distinct; which writer gets which id depends on the order the queue records them.

Exits 0 for each. Each line is on its writer's stdout; stderr is empty.

Preconditions:

- `file.arrived` routes to `alpha`.

Postconditions:

- The queue holds three new waiting events, one per add, with distinct ids.

## A writer meets a queue that stays busy

If the queue is still busy after 10 seconds of retrying, the add gives up.

Command:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}'
```

Output:

```
event: the queue stayed busy for 10s
```

Exits 1. The line is on stderr; stdout is empty.

Preconditions:

- The queue holds no events.
- Another process holds the queue busy for longer than 10 seconds.

Postconditions:

- Nothing has changed; no event was recorded.
- No wake-up was started.

## A writer adds an event of a type the program does not know

Command:

```
$ event add file.vanished scanner '{"path":"/data/inbox/scan-0001.pdf"}'
```

Output:

```
event: unknown type 'file.vanished'

see 'event types' for the known types
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- `file.vanished` is not a known type.

Postconditions:

- Nothing has changed; no wake-up was started.

## A writer gives an invalid source

Command:

```
$ event add file.arrived 'my scanner' '{"path":"/data/inbox/scan-0001.pdf"}'
```

Output:

```
event: invalid source 'my scanner'

a name is one or more letters, digits, '.', '_' or '-'
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed; no wake-up was started.

## A writer gives a body that is not a JSON object

Text that is not JSON, and JSON that is not an object, are both rejected the same way.

Command:

```
$ event add file.arrived scanner 'not json'
```

```
$ event add file.arrived scanner '["/data/inbox/scan-0001.pdf"]'
```

Output:

```
event: invalid body for file.arrived

the body is not a JSON object
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed; no wake-up was started.

## A writer gives a body with a field the type does not have

A `file.arrived` body allows only `path` and `label`.

Command:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf","size":2048}'
```

Output:

```
event: invalid body for file.arrived

unknown field 'size'
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed; no wake-up was started.

## A writer gives a body without a path

Command:

```
$ event add file.arrived scanner '{"label":"invoice"}'
```

Output:

```
event: invalid body for file.arrived

'path' is required
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed; no wake-up was started.

## A writer gives an empty or non-string path

Command:

```
$ event add file.arrived scanner '{"path":""}'
```

```
$ event add file.arrived scanner '{"path":42}'
```

Output:

```
event: invalid body for file.arrived

'path' must be a non-empty string
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed; no wake-up was started.

## A writer gives a label that is not a string

Command:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf","label":7}'
```

Output:

```
event: invalid body for file.arrived

'label' must be a string
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed; no wake-up was started.

## A writer's body has several problems

Only the first problem found is named, checked in this order: not a JSON object, an unknown field, a missing `path`, a `path` that is not a non-empty string, a `label` that is not a string.

Command:

```
$ event add file.arrived scanner '{"label":7,"size":2048}'
```

Output:

```
event: invalid body for file.arrived

unknown field 'size'
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed; no wake-up was started.

## A writer leaves out an argument

The error names the first missing argument.

Command:

```
$ event add
```

```
$ event add file.arrived
```

```
$ event add file.arrived scanner
```

Output, in the order of the commands above:

```
event: missing <type> for 'add'

see 'event help' for usage
```

```
event: missing <source> for 'add'

see 'event help' for usage
```

```
event: missing <body> for 'add'

see 'event help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed; no wake-up was started.

## A writer gives an extra argument

The error names the first extra argument.

Command:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}' urgent
```

Output:

```
event: unexpected argument 'urgent' for 'add'

see 'event help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed; no wake-up was started.

## A writer puts the key option after the body

Options come before the arguments; an option-looking word after them is an extra argument.

Command:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}' --key scan-0001
```

Output:

```
event: unexpected argument '--key' for 'add'

see 'event help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed; no wake-up was started.

## A writer gives the key option no value

A key option with nothing after it, or with the empty string, is rejected.

Command:

```
$ event add --key
```

```
$ event add --key '' file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}'
```

Output:

```
event: option '--key' needs a value

see 'event help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed; no wake-up was started.
