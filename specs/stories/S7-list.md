# Stories — list

An operator looks at the whole queue. `event list` prints every event, waiting and taken, oldest first (id order), one compact JSON line each, and changes nothing. An event is kept after it is taken: there are only two states, waiting and taken, and nothing is ever deleted or expires. Each line is the event's envelope followed by `"state":"waiting"` or `"state":"taken"`; a taken event also carries `"taken_by":"<agent>","taken_at":"<time>"` after its state, where `taken_at` is RFC 3339 UTC to the second. List has no options. The queue's location, its state failures and its busy limit are the frame S1 sets; list meets them as every queue command does. In the examples the queue is `/home/op/.local/state/event/events.db`.

## An operator lists the queue

The operator sees what has arrived, what is still waiting, and who took what and when.

Command:

```
$ event list
```

Output:

```
{"id":1,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:30:00Z","body":{"path":"/data/inbox/scan-0001.pdf"},"state":"taken","taken_by":"alpha","taken_at":"2026-01-05T09:31:12Z"}
{"id":2,"type":"file.arrived","source":"downloads","time":"2026-01-05T09:40:00Z","body":{"path":"/data/inbox/scan-0002.pdf","label":"invoice"},"state":"waiting"}
```

Exits 0. The lines are on stdout; stderr is empty.

Preconditions:

- Event 1 was taken by `alpha` at `2026-01-05T09:31:12Z`.
- Event 2 is waiting.

Postconditions:

- Nothing has changed.

## Listing leaves waiting events for their agent

List only reads. An event it shows as waiting is still handed out by the next take.

Command:

```
$ event list
$ event take alpha
```

Output:

```
{"id":1,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:40:00Z","body":{"path":"/data/inbox/scan-0001.pdf"},"state":"waiting"}
{"id":1,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:40:00Z","body":{"path":"/data/inbox/scan-0001.pdf"}}
```

The first line is the list's; the second is the take's.

Exits 0 for each. Each command's line is on its stdout; stderr is empty.

Preconditions:

- The route table maps `file.arrived` to `alpha`.
- Event 1 is the only event, and it is waiting.

Postconditions:

- The list changed nothing; the take marked event 1 taken by `alpha`.

## An operator lists an empty queue

Command:

```
$ event list
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- The queue holds no events, or does not exist yet.

Postconditions:

- No event was added. A queue that did not exist has been created, empty, as for every queue command.

## An operator gives list an argument

List takes no arguments; the first one given is reported.

Command:

```
$ event list alpha
```

Output:

```
event: unexpected argument 'alpha' for 'list'

see 'event help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed.
