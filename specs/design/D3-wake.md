# D3-wake

Package `internal/wake` sends the wake-up: the one line that tells a running agent its events are waiting. It knows nothing about the queue, routes or types. The CLI decides who to wake and when (D4); this package says what the line is, how it is sent through `claude`, and how the send is started in the background so `event add` can exit at once.

The line is contract, because the stories quote it and an agent recognizes it. The prompt that asks a headless session to deliver the line is copy: only an LLM reads it, so the design fixes only that it carries the line and the agent's name.

## Sending

`Send` works in two steps, each one run of `claude` through the `Runner` seam, both in the directory the caller gives (the CLI gives `TempDir`, a neutral folder, so the session carries no project's identity). First it lists the running sessions with `claude agents --json` and goes on only if the listing holds one object naming the agent with kind `interactive`; an agent that is absent, or present only as a background session, is not woken. Then it runs one short headless session named `events`, on a small model, without saving the session, allowed only the tools it needs to send a message, with the prompt after a `--` so the variadic `--tools` option cannot swallow it. The session is asked to answer SENT or FAILED; Send counts only an answer that begins with SENT as a confirmed send, so an answer like "FAILED: not SENT" is not one. Nothing is retried: a wake-up may be lost or repeated without harm, because take hands each event out once.

A hung `claude` must not keep the wake-up running for ever, so every call carries a context with a deadline: `CheckLimit` for the listing, `SendLimit` for the headless session, each counted from when that call starts. When a deadline passes, the real Runner kills the program and returns an error at once, even if a process the program started still holds its output open; Send treats that error like any other runner failure: a failed listing sends nothing, and a failed session is not retried.

The facts about `claude` relied on here were proven while this design was drafted, on a real machine: `claude --help` documents `-p`/`--print`, `-n`/`--name <name>`, `--model <model>`, `--no-session-persistence` (with `--print` only) and `--tools <tools...>`; `claude agents --help` documents `--json` as printing the active sessions, interactive and background, as a JSON array and exiting, without a terminal; and a real `claude agents --json` printed a JSON array of objects whose fields include `"name"` and `"kind"` with the value `"interactive"`. A probe run the same day in `/tmp`, with stdin from the null device, of `claude -p --model haiku --no-session-persistence --tools "SendMessage,ToolSearch" -- "<prompt>"` ran on the `haiku` alias, took the word after `--` as the prompt, and listed `SendMessage` and `ToolSearch` by those exact names among the session's available tools.

Tests never start a real `claude`. Send is tested with a fake Runner that records each call and returns scripted output. The number of calls at the Runner seam is observable, not an internal detail: each call is an external process, and the story requires that the send is run once and never retried. The fake also records each call's `ctx.Deadline()` and checks, against the clock at the moment of the call, that a deadline is set, no later than now plus the limit and later than now plus the limit less one second; the margin is generous and nothing sleeps. ExecRunner, the real side of the seam, is tested with the test binary itself standing in for the program: the test links or copies it into its own temporary directory under a made-up name, points `PATH` at that directory, and the helper reports its arguments, working directory, environment and whether its standard streams are the null device. The test compares the reported working directory with `dir` after resolving symlinks on both, since a temporary directory may sit behind one. For the kill, the helper starts a grandchild that inherits its stdout, reports both process ids through a FIFO, then blocks for ever; the test cancels the context, checks that Run returns an error even though the grandchild still holds the stdout open, and checks that the helper was reaped (signal 0 to its process id fails with ESRCH), with no sleeping. A cleanup kills the grandchild.

## Starting in the background

`Starter` is the seam the CLI calls after an add commits. `Detached` is its real side: it re-runs the program's own executable as `<Executable> __wake <agent>` in a new session, with every standard stream on the null device and the caller's environment, and returns as soon as the child has started. The child therefore outlives the add, and never holds the writer's stdout or stderr open, so a writer capturing add's output gets it back at once. The hidden `__wake` command that the child runs, and which calls Send, is D4's. Detached is tested by re-running the test binary as a helper, with two FIFOs in the test's temporary directory: the helper writes what it saw to the report FIFO, then blocks opening the release FIFO, and since opening a FIFO blocks until the other end opens, nothing sleeps. The test calls Start, checks that it returned, reads the report, and only then opens the release FIFO; a Start that waited for the child would deadlock until `go test` times out, so a waiting Start fails the test. A cleanup opens the release FIFO for writing with O_NONBLOCK, so it releases a helper that is waiting and never blocks when none is (the open then fails at once, and the cleanup ignores that failure).

## REQUIREMENTS

- R-BL9A-9FFK: Package `github.com/mgreenly/event/internal/wake` MUST export `func Line(agent string) string`.
- R-BMH6-N769: Package `wake` MUST export `func Prompt(agent string) string`, whose wording is copy.
- R-QJNE-8OJW: Package `wake` MUST export `type Runner interface { Run(ctx context.Context, dir, name string, args ...string) ([]byte, error) }`.
- R-QKVA-MGAL: Package `wake` MUST export `type ExecRunner struct{}` with the method `func (ExecRunner) Run(ctx context.Context, dir, name string, args ...string) ([]byte, error)`, so that `ExecRunner{}` satisfies `Runner`.
- R-QS6O-X2QR: Package `wake` MUST export `const CheckLimit = 15 * time.Second`.
- R-QTEL-AUHG: Package `wake` MUST export `const SendLimit = 90 * time.Second`.
- R-BQ4V-SIEC: Package `wake` MUST export `func TempDir(getenv func(string) string) string`.
- R-BSKO-K1VQ: Package `wake` MUST export `var ErrNotRunning error`, non-nil.
- R-BTSK-XTMF: Package `wake` MUST export `var ErrNotConfirmed error`, non-nil, for which `errors.Is(ErrNotConfirmed, ErrNotRunning)` and `errors.Is(ErrNotRunning, ErrNotConfirmed)` are both false.
- R-BV0H-BLD4: Package `wake` MUST export `func Send(r Runner, dir, agent string) error`.
- R-BW8D-PD3T: Package `wake` MUST export `type Starter interface { Start(agent string) error }`.
- R-BXGA-34UI: Package `wake` MUST export `type Detached struct { Executable string }` with the method `func (d Detached) Start(agent string) error`, so that a `Detached` value satisfies `Starter`.
- R-BYO6-GWL7: `Line(agent)` MUST return exactly `[event] events are waiting for <agent>: run 'event take <agent>'` with both occurrences of `<agent>` replaced by agent, and no trailing newline.
- R-BZW2-UOBW: For every agent, `Prompt(agent)` MUST contain `Line(agent)` verbatim as a substring.
- R-C13Z-8G2L: When `getenv("TMPDIR")` returns a non-empty string, `TempDir(getenv)` MUST return that string unchanged.
- R-C2BV-M7TA: When `getenv("TMPDIR")` returns the empty string, `TempDir(getenv)` MUST return `/tmp`, whatever the process's own environment holds.
- R-QM37-081A: `ExecRunner.Run(ctx, dir, name, args...)` MUST run the program `name` as resolved by a `PATH` search, a name containing a slash being used as a path.
- R-QNB3-DZRZ: `ExecRunner.Run(ctx, dir, name, args...)` MUST pass the program exactly `args` as its arguments, in the given order.
- R-QOIZ-RRIO: `ExecRunner.Run(ctx, dir, name, args...)` MUST run the program with `dir` as its working directory.
- R-2IUH-HGP1: When the program exits 0, `ExecRunner.Run` MUST return everything the program wrote to its stdout and a nil error.
- R-C4RO-DRAO: `ExecRunner.Run` MUST run the program with its stdin and its stderr each on the null device.
- R-C5ZK-RJ1D: `ExecRunner.Run` MUST run the program with the calling process's environment.
- R-C77H-5AS2: `ExecRunner.Run` MUST return a non-nil error when the program cannot be started, including when no program of that name is found on `PATH`.
- R-C8FD-J2IR: `ExecRunner.Run` MUST return a non-nil error when the program exits with a non-zero status.
- R-66SB-7SVY: When ctx is done while the program is still running, `ExecRunner.Run` MUST kill the program, reap it, and return a non-nil error, and MUST return even while a process the program started still holds the program's stdout open.
- R-QPQW-5J9D: `Send(r, dir, agent)` MUST make its first call to the Runner as `r.Run(ctx, dir, "claude", "agents", "--json")` for some context ctx.
- R-QVUE-2DYU: `Send` MUST make its first call to the Runner with a context that has a deadline, no later than `CheckLimit` after the moment of the call and no earlier than one second before that.
- R-CC32-ODQU: `Send` MUST treat agent as running if and only if that first call returned a nil error and its stdout, apart from surrounding white space, is exactly one JSON array holding at least one element that is a JSON object whose `"name"` member is a JSON string equal to agent (case-sensitive) and whose `"kind"` member, in that same object, is the JSON string `interactive`; other members and other elements are ignored.
- R-CDAZ-25HJ: When the first call returns a nil error but `Send` does not treat agent as running (stdout empty, not JSON, not an array, or with trailing data; agent absent; agent listed only with another kind; or name and kind matching only in different objects), `Send` MUST return `ErrNotRunning` having made exactly one call to the Runner.
- R-CEIV-FX88: When the first call returns a non-nil error, `Send` MUST return an error for which `errors.Is` matches that error, having made exactly one call to the Runner, whatever the call's stdout holds.
- R-QQYS-JB02: When `Send` treats agent as running, its second call to the Runner MUST be `r.Run(ctx, dir, "claude", "-p", "-n", "events", "--model", "haiku", "--no-session-persistence", "--tools", "SendMessage,ToolSearch", "--", Prompt(agent))`, with dir the value Send was given, `SendMessage,ToolSearch` as one argument, and `Prompt(agent)` as one last argument, for some context ctx.
- R-QX2A-G5PJ: When `Send` treats agent as running, it MUST make its second call to the Runner with a context that has a deadline, no later than `SendLimit` after the moment of the call and no earlier than one second before that.
- R-CGYO-7GPM: When `Send` treats agent as running, it MUST make exactly two calls to the Runner in all, whatever the second call returns.
- R-CI6K-L8GB: When the second call returns a nil error and its stdout, with leading and trailing white space removed, begins with `SENT` (case-sensitive), `Send` MUST return nil.
- R-CJEG-Z070: When the second call returns a nil error and its stdout, with leading and trailing white space removed, does not begin with `SENT` (for example empty, `FAILED`, `FAILED: not SENT`, or `sent`), `Send` MUST return `ErrNotConfirmed`.
- R-CKMD-CRXP: When the second call returns a non-nil error, `Send` MUST return an error for which `errors.Is` matches that error, even when the call's stdout begins with `SENT`.
- R-CLU9-QJOE: `Detached.Start(agent)` MUST start the program at `Executable` with exactly two arguments, `__wake` then agent.
- R-CN26-4BF3: `Detached.Start` MUST start the child in a new session, so that the child's session id is its own process id.
- R-COA2-I35S: `Detached.Start` MUST start the child with its stdin, stdout and stderr each on the null device, never on any of the caller's standard streams.
- R-CPHY-VUWH: `Detached.Start` MUST start the child with the calling process's environment.
- R-CQPV-9MN6: `Detached.Start` MUST return nil once the child has started, without waiting for the child to exit.
- R-CT5O-164K: `Detached.Start` MUST return a non-nil error when the program at `Executable` cannot be started.
