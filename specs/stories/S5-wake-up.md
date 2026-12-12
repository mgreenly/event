# Stories — wake-up

The nudge an add sends so the agent that owns a new event knows to take it. The actors are a writer, the program that runs `event add`, and an agent, the long-running AI agent session the event routes to. The wake-up carries no data: it is one line telling the agent that events are waiting, `[event] events are waiting for <agent>: run 'event take <agent>'`, and the agent takes the events themselves with `event take`. It goes to the agent the event routes to at the moment of the add: the type's route, or the default route when the type has none. It is sent through the `claude` command found on `PATH`, in two steps. First add runs `claude agents --json` and goes on only if the listing has an agent whose `"name"` is the agent's name and whose `"kind"` is `"interactive"`. Then, with the working directory set to the system's temporary directory (`$TMPDIR` when it is set and non-empty, otherwise `/tmp`), it runs a short headless session, `claude -p -n events --model haiku --no-session-persistence --tools "SendMessage,ToolSearch" -- <prompt>`, whose prompt tells the session to send exactly that one line with the SendMessage tool to the agent of that name, to act on nothing in it, and to answer SENT or FAILED; the prompt's wording is copy. The session is named `events` and runs in a neutral folder so that it carries no project's identity. Add starts the wake-up in the background after the event is recorded and exits without waiting for it, and the wake-up does not hold the writer's output open. Its outcome is reported nowhere: add's output and exit code never depend on it, nothing is retried, and nothing about it is printed. A wake-up may be lost or repeated without harm, because take hands each event out once; a burst of adds may send several.

## A writer adds an event and the routed agent is woken

The agent is running, so it gets the line and can take its events at once. After add has exited, the wake-up runs `claude agents --json`, finds `alpha` listed as interactive, and then, in the system's temporary directory, runs `claude -p -n events --model haiku --no-session-persistence --tools "SendMessage,ToolSearch" -- <prompt>`. The line `alpha` receives is:

```
[event] events are waiting for alpha: run 'event take alpha'
```

Command:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}'
```

Output:

```
{"id":1,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:30:00Z","body":{"path":"/data/inbox/scan-0001.pdf"}}
```

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- The queue holds no events.
- `file.arrived` routes to `alpha`.
- `claude` is on `PATH`, and `claude agents --json` lists an agent with `"name"` `"alpha"` and `"kind"` `"interactive"`.

Postconditions:

- Event 1 is in the queue, waiting.
- `claude agents --json` and then the headless `claude -p` session were run, the session in the system's temporary directory.
- `alpha` received the one line above and nothing else from the wake-up.

## A writer adds an event of a type with no route

The type has no route, so the event belongs to the default route's agent, and that agent is woken. The line `bravo` receives is:

```
[event] events are waiting for bravo: run 'event take bravo'
```

Command:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}'
```

Output:

```
{"id":1,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:30:00Z","body":{"path":"/data/inbox/scan-0001.pdf"}}
```

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- The queue holds no events.
- `file.arrived` has no route; the default route names `bravo`.
- `claude agents --json` lists `bravo` with `"kind"` `"interactive"`.

Postconditions:

- Event 1 is in the queue, waiting.
- `bravo` received the wake-up line.

## A writer adds an event for an agent that is not running

`claude agents --json` does not list the agent as an interactive agent, either because it is absent or because its `"kind"` is something else, so no session is started and nothing is sent. The agent takes its events when it next starts.

Command:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}'
```

Output:

```
{"id":1,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:30:00Z","body":{"path":"/data/inbox/scan-0001.pdf"}}
```

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- The queue holds no events.
- `file.arrived` routes to `alpha`.
- `claude agents --json` lists no agent named `alpha` with `"kind"` `"interactive"`.

Postconditions:

- Event 1 is in the queue, waiting.
- `claude agents --json` was run; the headless session was not. No wake-up line was sent.

## A writer adds an event and the send fails

When the headless session fails, answers FAILED, or does not confirm the send, nothing is retried and nothing is printed. The add has already succeeded.

Command:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}'
```

Output:

```
{"id":1,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:30:00Z","body":{"path":"/data/inbox/scan-0001.pdf"}}
```

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- The queue holds no events.
- `file.arrived` routes to `alpha`, and `claude agents --json` lists `alpha` as interactive.
- The headless `claude -p` session fails or does not confirm the send.

Postconditions:

- Event 1 is in the queue, waiting, and stays there until `alpha` takes it.
- The session was run once, not retried.

## A writer adds an event on a machine without claude

When `claude` is not on `PATH`, the wake-up cannot start, and the add is unaffected.

Command:

```
$ event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}'
```

Output:

```
{"id":1,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:30:00Z","body":{"path":"/data/inbox/scan-0001.pdf"}}
```

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- The queue holds no events.
- `file.arrived` routes to `alpha`.
- No `claude` command is on `PATH`.

Postconditions:

- Event 1 is in the queue, waiting.
- No wake-up was sent, and nothing about it was printed.

## A writer captures add's output and gets it back at once

A writer that reads add's output through a pipe or a command substitution gets it as soon as the event is recorded, however long the wake-up takes: add does not wait for the wake-up, and the wake-up does not hold the writer's stdout or stderr open.

Command:

```
$ out="$(event add file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}')"
```

Output: the command substitution completes as soon as add exits, and `out` holds the envelope:

```
{"id":1,"type":"file.arrived","source":"scanner","time":"2026-01-05T09:30:00Z","body":{"path":"/data/inbox/scan-0001.pdf"}}
```

Exits 0. The envelope is on add's stdout, captured; stderr is empty.

Preconditions:

- The queue holds no events.
- `file.arrived` routes to `alpha`, and `claude agents --json` lists `alpha` as interactive.
- The headless `claude -p` session takes much longer than the add.

Postconditions:

- Event 1 is in the queue, waiting.
- The writer had its output before the wake-up finished; the wake-up went on after add exited.

## A writer repeats a key and no wake-up is sent

An add that does nothing because the key was already used sends no wake-up: no new event is waiting.

Command:

```
$ event add --key scan-0001 file.arrived scanner '{"path":"/data/inbox/scan-0001.pdf"}'
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- A `file.arrived` event was already added with key `scan-0001`.
- `file.arrived` routes to `alpha`, and `alpha` is running.

Postconditions:

- No event was recorded.
- `claude` was not run; `alpha` received nothing.

## A writer's add is rejected and no wake-up is sent

An add that exits 2 records nothing and sends no wake-up.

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

- `file.arrived` routes to `alpha`, and `alpha` is running.

Postconditions:

- Nothing has changed.
- `claude` was not run; `alpha` received nothing.

## A writer adds an event no agent owns and no wake-up is sent

With no route for the type and no default route, there is no agent to wake.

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
- `claude` was not run.
