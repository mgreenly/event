# D4-cli

The command line of `event`: every command's grammar, its output, its diagnostics and its exit code. Package `internal/cli` holds the whole command-line surface behind one entry point, `Run`, which takes the arguments (without the program name) and a `Deps` value carrying everything the outside world provides: the two output streams, the environment, the clock, the way to wait, the way to start a detached wake-up, and the way to run `claude`. The binary's `main` only wires the real dependencies into `Run` and exits with its code. Package `internal/version` holds the one value the release bumps, `Version`; its value is data, set by the release and never stated by a requirement.

The CLI is a thin layer over the other packages. It parses and checks the command line, looks up the type in `internal/types` (D1), checks names, validates the body with the type's `Validate`, and only then opens the queue of `internal/queue` (D2) at the path `queue.Path` resolves from the injected environment. The wake-up after an add goes through the injected `wake.Starter` (D3), and the hidden `__wake` command, which is what the detached starter runs, goes through the injected `wake.Runner`. Nothing here reads the process environment, the real clock or real processes directly, so tests drive `Run` with a temporary home, a fake clock whose sleep advances it, a recording starter and a recording runner.

Exit codes follow the frame the stories set: 0 is success, 1 means a well-formed command could not be done, 2 means the command line is wrong. A command that exits 2 has never opened or created the queue, so it has changed nothing and started nothing. Diagnostics go to stderr; their first line begins `event: `, and any detail follows one empty line later. The diagnostics the stories quote are contract and are stated here exactly. The help text is copy: it lives in the constant `Help`, and no requirement says what it reads.

Options come before positional arguments. Only two options exist besides `--help`/`-h`: `--version` at the top level and `--key <text>` on `add`. After the first positional argument every word is positional, so an option-looking word there is an extra argument. `--help` or `-h` anywhere on the line wins over everything else.

The commands that touch the queue are `add`, `take`, `list`, `routes` and the three `route` subcommands. `help`, `--version`, `types`, `type` and the hidden `__wake` never touch it and work where no state directory exists. Every queue command, a reader such as `list` or `routes` included, retries while the queue is busy; a held write lock only blocks the commands that write.

Writing the output can fail, for example when stdout is a full device. For `take` the events are already taken when that happens, and the diagnostic says so; every other command reports that it could not write its output.

## REQUIREMENTS

### Declarations

- R-7MZ4-94S0: Package `internal/version` MUST export `const Version string`.
- R-V9QP-IGD5: `version.Version` MUST consist of `v`, then three dot-separated non-negative decimal integers, optionally followed by `-` and a non-empty suffix of ASCII letters, digits, `.` and `-`.
- R-VAYL-W83U: Package `internal/cli` MUST export `type Deps struct { Stdout, Stderr io.Writer; Getenv func(string) string; Now func() time.Time; Sleep func(time.Duration); Starter wake.Starter; Runner wake.Runner }`.
- R-VC6I-9ZUJ: Package `internal/cli` MUST export `func Run(args []string, d Deps) int`, where `args` excludes the program name and the result is the exit code.
- R-VDEE-NRL8: Package `internal/cli` MUST export the copy constant `const Help string`, the program's help text.
- R-7O70-MWIP: The program's command line MUST accept these forms: `help`; `--version`; `types`; `type <name>`; `add [--key <text>] <type> <source> <body>`; `take <agent>`; `list`; `routes`; `route set <type> <agent>`; `route remove <type>`; `route default <agent>`; the hidden `__wake <agent>`; and the options `--help` and `-h`, accepted at any position.

### Help and version

- R-VFU7-FB2M: When `args` is empty, is exactly `help`, or contains a word equal to `--help` or `-h` at any position, `Run` MUST write exactly `Help` to `Stdout`, write nothing to `Stderr`, and return 0.
- R-VH23-T2TB: When `Run` prints `Help` because a word equals `--help` or `-h`, it MUST carry out and check nothing else on the line: an otherwise invalid line still returns 0, no queue directory or database is created, no event or route changes, and neither `Starter` nor `Runner` is called.
- R-VIA0-6UK0: `Help` MUST NOT contain the text `__wake`.
- R-VJHW-KMAP: When `args` is exactly `--version`, `Run` MUST write `version.Version` followed by one newline, and nothing else, to `Stdout`, write nothing to `Stderr`, and return 0.
- R-2JMI-3BOS: When `args` begins with `--version` and a later word does not begin with `-`, and no word between them begins with `-`, `Run` MUST report the usage diagnostic `event: unexpected argument '<w>' for '--version'`, where `<w>` is the first such word; a word beginning with `-` that comes first is an unknown option.

### Diagnostic shapes

- R-VLXP-C5S3: A usage diagnostic MUST be reported by writing to `Stderr` exactly its first line, a newline, an empty line, and `see 'event help' for usage` followed by a newline, writing nothing to `Stdout`, and returning 2.
- R-VN5L-PXIS: When a command's type argument (`type`, `add`, `route set`, `route remove`) is a name `types.Lookup` does not find, `Run` MUST write to `Stderr` exactly `event: unknown type '<name>'`, a newline, an empty line, and `see 'event types' for the known types` followed by a newline, write nothing to `Stdout`, and return 2.
- R-VODI-3P9H: A name (an agent or a source) MUST be valid exactly when it is non-empty and every byte is an ASCII letter, an ASCII digit, `.`, `_` or `-`.
- R-VPLE-HH06: When the agent argument of `take`, `route set`, `route default` or `__wake` is not a valid name, `Run` MUST write to `Stderr` exactly `event: invalid agent name '<agent>'`, a newline, an empty line, and `a name is one or more letters, digits, '.', '_' or '-'` followed by a newline, write nothing to `Stdout`, and return 2.
- R-VQTA-V8QV: When the source argument of `add` is not a valid name, `Run` MUST write to `Stderr` exactly `event: invalid source '<source>'`, a newline, an empty line, and `a name is one or more letters, digits, '.', '_' or '-'` followed by a newline, write nothing to `Stdout`, and return 2.
- R-VS17-90HK: When the type's `Validate` rejects `add`'s body, `Run` MUST write to `Stderr` exactly `event: invalid body for <type>`, a newline, an empty line, and the returned error's `Error()` text followed by a newline, write nothing to `Stdout`, and return 2.
- R-NQWL-WB1S: In every diagnostic line, wherever caller-supplied text is written (the word of an unknown command, an unknown option or an unexpected argument, an agent name, a source, a type name, and the path of `cannot open the queue at`), each byte below 0x20 and the byte 0x7F MUST be written as a backslash, `x` and two lowercase hex digits, and every other byte unchanged, so the line never spans lines: `take` given the agent `al`, a line feed and `pha` writes the first line `event: invalid agent name 'al\x0apha'`. The `> `-quoted lines of an underlying error and the detail line `Validate` returns are written as given. This escaping applies to the caller text placed in those lines and takes precedence over any requirement that places that text verbatim.
- R-VUH0-0JYY: An exit-1 diagnostic other than the queue-open failure MUST be reported by writing to `Stderr` exactly its one line followed by a newline and returning 1; for the diagnostics of a missing state directory, a busy queue and a missing route, nothing is written to `Stdout`.

### Command-line checks

- R-VVOW-EBPN: When the first word of `args` does not begin with `-` and is not a command of the command line (including the word `version`), `Run` MUST report the usage diagnostic `event: unknown command '<word>'`.
- R-VWWS-S3GC: When the word after `route` does not begin with `-` and is not `set`, `remove` or `default`, `Run` MUST report the usage diagnostic `event: unknown command 'route <word>'`.
- R-VY4P-5V71: A word that begins with `-` and comes before the first positional argument (the first word of `args` included, and before `route`'s subcommand word) MUST be treated as an option, and an option the command does not define MUST be reported as the usage diagnostic `event: unknown option '<word>'`; besides `--help` and `-h`, the only defined options are `--version` as the first word and `--key` on `add`, so `--key=<text>`, `--` and `-` are unknown options.
- R-GPL5-QBVU: After a command's first positional argument every word MUST be treated as positional, and the first word beyond the arguments the command takes MUST be reported as the usage diagnostic `event: unexpected argument '<word>' for '<command>'`, where `<command>` is `--version`, `help`, `types`, `type`, `add`, `take`, `list`, `routes`, `route set`, `route remove`, `route default` or `__wake`.
- R-7PEX-0O9E: On `add`, unless it is `--help` or `-h`, the word following `--key` MUST be taken as the key's value whatever it begins with.
- R-W1SE-B6F4: On `add`, when `--key` is given more than once, the last value MUST be the key the event is recorded under.
- R-W30A-OY5T: On `add`, when `--key` is the last word or its value is the empty string, `Run` MUST report the usage diagnostic `event: option '--key' needs a value`.
- R-W487-2PWI: `type` with no argument MUST report the usage diagnostic `event: missing <name> for 'type'`.
- R-W5G3-GHN7: `take` with no argument MUST report the usage diagnostic `event: missing <agent> for 'take'`.
- R-W6NZ-U9DW: `__wake` with no argument MUST report the usage diagnostic `event: missing <agent> for '__wake'`.
- R-W7VW-814L: `route` with no subcommand MUST report the usage diagnostic `event: missing <subcommand> for 'route'`.
- R-W93S-LSVA: `route set` MUST report the usage diagnostic `event: missing <type> for 'route set'` when given no argument and `event: missing <agent> for 'route set'` when given one.
- R-WABO-ZKLZ: `route remove` with no argument MUST report the usage diagnostic `event: missing <type> for 'route remove'`.
- R-WBJL-DCCO: `route default` with no argument MUST report the usage diagnostic `event: missing <agent> for 'route default'`.
- R-WCRH-R43D: `add` MUST report the usage diagnostic `event: missing <type> for 'add'` when given no positional argument, `event: missing <source> for 'add'` when given one, and `event: missing <body> for 'add'` when given two.
- R-WF7A-INKR: `Run` MUST check a command line in this order and report only the first failure: options from left to right, then a missing argument, then an extra argument, then the type, then the names (for `route set` the agent, for `add` the source), then the body.
- R-WGF6-WFBG: When `Run` returns 2, it MUST NOT have created the state directory or the database, changed any event or route, or called `Starter` or `Runner`.

### The queue frame

- R-WHN3-A725: `add`, `take`, `list`, `routes`, `route set`, `route remove` and `route default` MUST use the queue at the path `queue.Path(d.Getenv)` returns, opened with `d.Now` as its clock and `d.Sleep` as its wait, and MUST NOT read the process environment.
- R-GQT2-43MJ: Each of `add`, `take`, `list`, `routes`, `route set`, `route remove` and `route default`, given a valid command line, MUST open the queue with `queue.Open` at `queue.Path(d.Getenv)`, so after it runs on a temporary home with no queue the database exists there, in the directory and with the modes D2 gives a created queue.
- R-WIUZ-NYSU: `help`, `--version`, `types`, `type` and `__wake` MUST succeed when `d.Getenv` returns the empty string for every variable, and MUST NOT create the state directory or the database.
- R-WK2W-1QJJ: When a queue command finds no state directory (`queue.Path` returns `queue.ErrNoStateDir`), `Run` MUST report the exit-1 diagnostic `event: no state directory: set XDG_STATE_HOME or HOME` and create nothing.
- R-WLAS-FIA8: When the queue cannot be opened (`queue.Open` returns a `*queue.OpenError`), `Run` MUST write to `Stderr` exactly `event: cannot open the queue at <path>` with the error's `Path`, a newline, an empty line, and then each line of the error's `Err.Error()` text prefixed `> ` and followed by a newline, write nothing to `Stdout`, and return 1.
- R-GS0Y-HVD8: When `add`, `take` with a waiting event routed to its agent, `route set`, `route remove` or `route default` finds the queue held busy by another writer until `queue.BusyLimit` has elapsed by `d.Now`, `Run` MUST report the exit-1 diagnostic `event: the queue stayed busy for 10s`, having changed no event or route and called no `Starter`, and having waited only through `d.Sleep`.

### add

- R-GT8U-VN3X: A valid `add` whose event is recorded and has an owning agent MUST write to `Stdout` exactly the bytes the recorded `queue.Event`'s `MarshalJSON` returns followed by one newline, write nothing to `Stderr`, and return 0.
- R-WOYH-KTIB: `add` MUST record as the event's body the text its type's `Validate` returns for the given body, so the envelope's body is the writer's object without its spacing and with its fields in the writer's order.
- R-7QMT-EG03: `add` with a key under which an event of the same type was already added, waiting or taken, MUST write nothing to `Stdout` or `Stderr`, record no event, and return 0, whatever valid source and body it is given.
- R-2KUE-H3FH: When a recorded event's type has no route and no default route is set, `add` MUST write to `Stdout` exactly the bytes the recorded `queue.Event`'s `MarshalJSON` returns followed by one newline, write exactly `event: no route for '<type>' and no default route; the event waits until one is set` followed by a newline to `Stderr`, and return 0.
- R-7RUP-S7QS: When `add` records a new event whose type routes to an agent at the moment of the add (its route, else the default), it MUST call `d.Starter.Start` exactly once, with that agent, and only after the event is in the queue.
- R-7T2M-5ZHH: `add` MUST NOT call `d.Starter.Start` when it returns 2, when its key was already used, when the event has no owning agent, or when the queue is busy, cannot be opened or has no state directory.
- R-WTU3-3WH3: `add`'s output and exit code MUST NOT depend on the result of `d.Starter.Start`: an error from it leaves the envelope on `Stdout`, `Stderr` empty and the exit code 0.
- R-WV1Z-HO7S: `add` MUST NOT call `d.Runner`.
- R-WW9V-VFYH: When `add` records a new event but writing its envelope to `Stdout` fails, the event MUST stay recorded and `d.Starter.Start` MUST still be called as for any new owned event.

### take

- R-GUGR-9EUM: A valid `take <agent>` MUST write to `Stdout`, for each event `queue.Take` hands to that agent, in id order, exactly the bytes its `queue.Event` `MarshalJSON` returns followed by a newline, write nothing to `Stderr`, and return 0; when no event is waiting for the agent it writes nothing and returns 0.
- R-WYPO-MZFV: `take` MUST NOT call `d.Starter` or `d.Runner`.
- R-GVON-N6LB: When writing a taken event to `Stdout` fails, `take` MUST report the exit-1 diagnostic `event: cannot write the taken events`; this takes precedence over any requirement that says `take` returns 0 or leaves `Stderr` empty.
- R-X2DD-SANY: When `take`'s write fails, every event that take marked MUST stay taken by the agent: a later `list` shows each as taken and a later `take` for the agent does not print it.

### list

- R-GWWK-0YC0: A valid `list` MUST write to `Stdout`, for every event in the queue, in id order, exactly the bytes its `queue.Entry` `MarshalJSON` returns followed by a newline, write nothing to `Stderr`, return 0, and change no event.

### routes and route

- R-X4T6-JU5C: A valid `routes` MUST write to `Stdout` first `default <agent>` when a default route is set, then `<type> <agent>` for each route sorted by type, each line followed by a newline and its fields separated by one space, write nothing to `Stderr`, and return 0; with no routes and no default it writes nothing.
- R-X612-XLW1: A valid `route set <type> <agent>` MUST make the type route to that agent, replacing any route it had, write nothing to `Stdout` or `Stderr`, and return 0.
- R-X78Z-BDMQ: A valid `route remove <type>` for a type that has a route MUST remove that route, leave the default unchanged, write nothing to `Stdout` or `Stderr`, and return 0.
- R-X8GV-P5DF: `route remove <type>` for a known type that has no route MUST report the exit-1 diagnostic `event: no route for '<type>'` and change nothing.
- R-X9OS-2X44: A valid `route default <agent>` MUST make that agent the default route, replacing any default, write nothing to `Stdout` or `Stderr`, and return 0.

### types and type

- R-XAWO-GOUT: `types` MUST write to `Stdout`, for each type in `types.All()` in that order, its `Name`, a tab, its `Summary` and a newline, write nothing to `Stderr`, and return 0.
- R-XC4K-UGLI: `type <name>` for a known type MUST write to `Stdout` that type's `Describe()` text, followed by a newline only when the text does not already end in one, write nothing to `Stderr`, and return 0.

### Output failures

- R-GY4G-EQ2P: When writing the product of `help` (any form of it), `--version`, `types`, `type`, `add`, `list` or `routes` to `Stdout` fails, `Stderr` MUST hold exactly `event: cannot write the output` followed by a newline and nothing else (an unrouted add's no-route warning is not written), and `Run` MUST return 1; this takes precedence over any requirement that says the command returns 0 or what it writes to `Stderr`.
- R-7WQB-BAPK: After a write to `Stdout` fails, `take` and `list` MUST attempt no further write to `Stdout`.

### The hidden wake command

- R-XEKD-M02W: A valid `__wake <agent>` MUST make through `d.Runner` exactly the calls, with the same directories, names and arguments in the same order, that `wake.Send(d.Runner, wake.TempDir(d.Getenv), agent)` makes.
- R-XFS9-ZRTL: A valid `__wake <agent>` MUST write nothing to `Stdout` or `Stderr`, call no `d.Starter`, and return 0 whatever the outcome of the send, including a `Runner` error, a not-running agent and an unconfirmed send.
