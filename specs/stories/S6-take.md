# Stories — take

An agent takes the events that are waiting for it. `event take <agent>` finds, in one short transaction, every waiting event whose type routes to `<agent>` now, marks each taken by that agent at that moment, and only after the transaction commits prints their envelopes on stdout, one compact JSON line each, in id order. An event's agent is looked up at take time, never stamped on the event when it is added: the event goes to the agent its type's route names, or to the default agent when its type has no route. Each event is handed out exactly once; a taken event stays in the queue, marked taken, and is never handed out again. Taking never sends a wake-up. The queue's location, its state failures and its busy limit are the frame S1 sets; take meets them as every queue command does. In the examples the home directory is `/home/op` and the queue is `/home/op/.local/state/event/events.db`.

## An agent takes the events waiting for it

An agent woken by a wake-up, or starting up, takes its events. It gets every waiting event routed to it, oldest first, and from then on those events are its own: no other take hands them out.

Command:

```
$ event take alpha
```

Output:

```
{"id":1,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:30:00Z","body":{"path":"/data/inbox/scan-0001.pdf","label":"invoice"}}
{"id":2,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:30:41Z","body":{"path":"/data/inbox/scan-0002.pdf"}}
```

Exits 0. The lines are on stdout; stderr is empty.

Preconditions:

- The route table maps `file.arrived` to `alpha`.
- Events 1 and 2 above are waiting.

Postconditions:

- Events 1 and 2 are taken, by `alpha`, at the moment of the take; `event list` shows each with `"state":"taken","taken_by":"alpha"` and that `taken_at`.
- No wake-up was sent.

## An agent takes again and gets nothing new

A second take does not hand out events the first already handed out.

Command:

```
$ event take alpha
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- The route table maps `file.arrived` to `alpha`.
- Events 1 and 2 were handed to `alpha` by an earlier take; no event has been added since.

Postconditions:

- Nothing has changed. Events 1 and 2 are still taken by `alpha`, with their original `taken_at`.

## An agent takes when nothing is waiting for it

Command:

```
$ event take alpha
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- No waiting event's type routes to `alpha`: the queue is empty, or every event is taken, or the waiting ones route to another agent.

Postconditions:

- Nothing has changed.

## An agent named in no route takes

An agent name is not registered anywhere but the route table, and take does not check it against that table. An agent no route or default names simply has nothing waiting.

Command:

```
$ event take charlie
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- The route table maps `file.arrived` to `alpha`, the default is `bravo`, and `charlie` appears in neither.
- Events are waiting for `alpha`.

Postconditions:

- Nothing has changed. The events waiting for `alpha` are still waiting.

## The default agent takes events whose type has no route

When a type has no route, its events go to the default agent.

Command:

```
$ event take bravo
```

Output:

```
{"id":3,"type":"file.arrived","source":"downloads","time":"2026-01-05T10:02:17Z","body":{"path":"/data/inbox/scan-0003.pdf"}}
```

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- `file.arrived` has no route; the default is `bravo` (set with `event route default bravo`).
- Event 3 above is waiting.

Postconditions:

- Event 3 is taken by `bravo`.

## An operator repoints a route and the waiting events move with it

Because routes are looked up at take time, repointing a type hands its waiting events to the new agent. Events already taken stay with the agent that took them.

Command:

```
$ event route set file.arrived bravo
$ event take bravo
```

Output:

```
{"id":4,"type":"file.arrived","source":"scanner","time":"2026-01-05T11:15:00Z","body":{"path":"/data/inbox/scan-0004.pdf"}}
```

Exits 0. The `route set` prints nothing; the take's line is on stdout; stderr is empty.

Preconditions:

- The route table maps `file.arrived` to `alpha`.
- Event 1 was taken by `alpha`; event 4 above is waiting.

Postconditions:

- Event 4 is taken by `bravo`.
- Event 1 is still taken by `alpha`, unchanged.
- A take by `alpha` now prints nothing.

## An operator changes the default and the unrouted waiting events move with it

Changing the default moves the waiting events of every type that has no route. Taken events are unaffected.

Command:

```
$ event route default charlie
$ event take charlie
```

Output:

```
{"id":5,"type":"file.arrived","source":"downloads","time":"2026-01-05T12:00:05Z","body":{"path":"/data/inbox/scan-0005.pdf"}}
```

Exits 0. The `route default` prints nothing; the take's line is on stdout; stderr is empty.

Preconditions:

- `file.arrived` has no route; the default is `bravo`.
- Event 3 was taken by `bravo`; event 5 above is waiting.

Postconditions:

- Event 5 is taken by `charlie`.
- Event 3 is still taken by `bravo`, unchanged.
- A take by `bravo` now prints nothing.

## An event added during a take goes out in the next take

A writer may add an event while the agent is taking. The event is neither lost nor handed out twice: either the running take hands it out, or it stays waiting and the next take does.

Command:

```
$ event take alpha
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0006.pdf"}'
$ event take alpha
```

The first take and the add run at the same moment; the second take runs after both have finished.

Output: the first take prints the events waiting when its transaction ran; event 6 appears in exactly one of the two takes' output, never both and never neither.

Exits 0 for each command. Each command's lines are on its stdout; stderr is empty.

Preconditions:

- The route table maps `file.arrived` to `alpha`.
- The queue holds events 1 to 5, all of type `file.arrived`; events 4 and 5 are waiting and the rest are taken, so events are waiting for `alpha` when the first take starts.

Postconditions:

- Event 6 is taken by `alpha`, handed out once.
- Every event that was waiting for `alpha` is taken by `alpha`.

## Two takes at the same moment never hand out the same event

Two takes may run at once, for the same agent or for different agents. Each event goes to exactly one of them.

Command:

```
$ event take alpha
$ event take alpha
```

The two run at the same moment.

Output: between them the two takes print every event that was waiting for `alpha`, each in exactly one take's output, each take's lines in id order. Which take gets which events is not fixed; one may print nothing.

Exits 0 for each. Each take's lines are on its stdout; stderr is empty.

Preconditions:

- The route table maps `file.arrived` to `alpha`.
- Events 1 to 4 are waiting.

Postconditions:

- Events 1 to 4 are each taken by `alpha` exactly once.
- A further take by `alpha` prints nothing.

## An agent gives an invalid name

Command:

```
$ event take 'al pha'
```

Output:

```
event: invalid agent name 'al pha'

a name is one or more letters, digits, '.', '_' or '-'
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed.

## An agent forgets its name

Command:

```
$ event take
```

Output:

```
event: missing <agent> for 'take'

see 'event help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed.

## An agent gives more than one name

Take names one agent; the first word after it is reported.

Command:

```
$ event take alpha bravo
```

Output:

```
event: unexpected argument 'bravo' for 'take'

see 'event help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any queue.

Postconditions:

- Nothing has changed.

## An agent takes but its output cannot be written

The events are marked taken before the output is written, so a failed write does not return them to waiting: they stay taken, visible in `event list`, and no later take hands them out.

Command:

```
$ event take alpha > /dev/full
```

Output:

```
event: cannot write the taken events
```

Exits 1. The line is on stderr; stdout could not be written.

Preconditions:

- The route table maps `file.arrived` to `alpha`.
- Events 1 and 2 are waiting.

Postconditions:

- Events 1 and 2 are taken by `alpha`; `event list` shows them taken.
- A further take by `alpha` prints nothing.
