# D2 — queue

Package `internal/queue` is the queue: one SQLite database file holding the events, their state, and the route table. It knows where the file lives, opens and creates it, records events, hands them out exactly once, lists them, and keeps the routes. It checks no names and no bodies; the command line (D4) checks those before it calls in, and turns the errors declared here into diagnostics and exit codes.

## Storage

The database is read and written with `modernc.org/sqlite`, a pure-Go SQLite that registers the `database/sql` driver name `sqlite`. It is chosen because the binary is built with `CGO_ENABLED=0`: a pure-Go driver keeps the binary static and needs no `sqlite3` command or C library on the machine. The file is an ordinary SQLite database, so a test can open the same file with the same driver, which is how a busy database is simulated.

The file lives at `$XDG_STATE_HOME/event/events.db` when `XDG_STATE_HOME` is an absolute path, and otherwise at `$HOME/.local/state/event/events.db`. `Path` works this out from an injected environment lookup and touches nothing; `Open` creates what is missing. A queue that does not exist yet is an empty queue: no events, no routes, no default. When the file cannot be opened or created, as when its directory is not writable, `Open` reports the path and the cause and leaves no database behind.

## Events

An event has an id the queue assigns (1, 2, 3, … with no gaps and no reuse), a type, a source, the time it was recorded (UTC, whole seconds), and a body the caller has already validated and compacted. The queue stores the body's bytes verbatim and writes them back verbatim, so the envelope line carries exactly what the writer gave. An event is waiting or taken; taken records who took it and when. Nothing is ever deleted.

A key, when given, makes an add idempotent within its type: a second add of the same type and key records nothing, whether the first event is waiting or taken. Keys of different types never collide, and keyless adds never collide with anything.

`Event` and `Entry` produce their own JSON lines. A caller should write the bytes `MarshalJSON` returns directly (or through an encoder with HTML escaping turned off), because `encoding/json`'s `Marshal` re-escapes `<`, `>` and `&` in a marshaler's output.

## Routes and taking

The route table maps a type to one agent, plus an optional default agent for every type with no route. An event's agent is looked up when it is taken, never stamped when it is added, so repointing a route or changing the default moves that type's waiting events and leaves taken ones where they are. `Add` reports the agent the event routes to at the moment of the add so the caller can start a wake-up; that report records nothing.

`Take` marks every waiting event that routes to the agent as taken in one short transaction, and only after it commits hands the events, one at a time in id order, to a callback. If the callback fails (the output cannot be written), the events stay taken. `List` hands every event to a callback the same way. Neither ever collects all events in memory.

## Contention

Any number of processes use the file at once. An operation that finds the database busy waits through the injected `Sleep` and tries again, and gives up with `ErrBusy` once `BusyLimit` has elapsed by the injected clock, having changed nothing. Readers retry the same way if they ever find the database busy, though a held write transaction need not block them. No transaction is held across anything slow: callbacks run after commit. In tests, separate `Queue` handles on one file stand in for processes, and a fake `Sleep` advances a fake clock.

## REQUIREMENTS

- R-4R6K-M7ZL: Package `internal/queue` (import path `github.com/mgreenly/event/internal/queue`) MUST export `const BusyLimit = 10 * time.Second`.
- R-4SEG-ZZQA: Package `queue` MUST export `var ErrNoStateDir error`, non-nil.
- R-4TMD-DRGZ: Package `queue` MUST export `var ErrBusy error`, non-nil.
- R-4UU9-RJ7O: Package `queue` MUST export `var ErrNoRoute error`, non-nil.
- R-4W26-5AYD: Package `queue` MUST export `type OpenError struct { Path string; Err error }` with methods `func (e *OpenError) Error() string` and `func (e *OpenError) Unwrap() error`.
- R-4XA2-J2P2: Package `queue` MUST export `func Path(getenv func(string) string) (string, error)`.
- R-4YHY-WUFR: Package `queue` MUST export `type Options struct { Now func() time.Time; Sleep func(time.Duration) }`.
- R-4ZPV-AM6G: Package `queue` MUST export an opaque `type Queue` and `func Open(path string, opts Options) (*Queue, error)`.
- R-50XR-ODX5: `*Queue` MUST have the method `Close() error`.
- R-525O-25NU: Package `queue` MUST export `type Event struct { ID int64; Type string; Source string; Time time.Time; Body string }` with the value-receiver method `MarshalJSON() ([]byte, error)`.
- R-53DK-FXEJ: Package `queue` MUST export `type Entry struct { Event; Taken bool; TakenBy string; TakenAt time.Time }` (embedding `Event`) with its own value-receiver method `MarshalJSON() ([]byte, error)`.
- R-54LG-TP58: Package `queue` MUST export `type AddResult struct { Event Event; New bool; Agent string }`.
- R-55TD-7GVX: `*Queue` MUST have the method `Add(typ, source, key, body string) (AddResult, error)`.
- R-5719-L8MM: `*Queue` MUST have the method `Take(agent string, fn func(Event) error) error`.
- R-5895-Z0DB: `*Queue` MUST have the method `List(fn func(Entry) error) error`.
- R-5AOY-QJUP: Package `queue` MUST export `type Route struct { Type, Agent string }`.
- R-5BWV-4BLE: Package `queue` MUST export `type Routes struct { Default string; ByType []Route }`.
- R-5D4R-I3C3: `*Queue` MUST have the method `SetRoute(typ, agent string) error`.
- R-5ECN-VV2S: `*Queue` MUST have the method `RemoveRoute(typ string) error`.
- R-5FKK-9MTH: `*Queue` MUST have the method `SetDefault(agent string) error`.
- R-5GSG-NEK6: `*Queue` MUST have the method `Routes() (Routes, error)`.
- R-5I0D-16AV: When `getenv("XDG_STATE_HOME")` is an absolute path, `Path` MUST return `filepath.Join` of that value, `event` and `events.db`, and a nil error, whatever `HOME` is.
- R-5J89-EY1K: When `getenv("XDG_STATE_HOME")` is empty or not an absolute path and `getenv("HOME")` is non-empty, `Path` MUST return `filepath.Join` of the `HOME` value, `.local`, `state`, `event` and `events.db`, and a nil error.
- R-5KG5-SPS9: When `getenv("XDG_STATE_HOME")` is empty or not an absolute path and `getenv("HOME")` is empty, `Path` MUST return an empty string and an error for which `errors.Is(err, ErrNoStateDir)` is true.
- R-5LO2-6HIY: `Path` MUST NOT create, open or change anything on the file system.
- R-5MVY-K99N: The queue database MUST be a single SQLite database file at the path given to `Open`, which the `database/sql` driver `sqlite` registered by `modernc.org/sqlite` can open, read and write while a `Queue` has it open.
- R-5O3U-Y10C: When the directory that would hold the database is missing, `Open` MUST create it and every missing directory above it, each with permission bits 0700.
- R-5PBR-BSR1: When the database file is absent, `Open` MUST create it with permission bits 0600.
- R-5QJN-PKHQ: `Open` MUST NOT change the permission bits of a directory or database file that already existed.
- R-5SZG-H3Z4: Every file the queue creates in the database's directory while it is open (the database and any file SQLite keeps beside it) MUST have no permission bits beyond 0600.
- R-5U7C-UVPT: A database `Open` has just created MUST hold no events, no routes and no default: `List` calls fn never, and `Routes` returns a `Routes` whose `Default` is empty and whose `ByType` has length zero.
- R-ZE35-DMQL: Events and routes recorded through one `Queue` MUST be visible, unchanged, through `List` and `Routes` of a `Queue` opened on the same path after the first is closed.
- R-ZFB1-REHA: Events and routes recorded through one `Queue` MUST be visible, unchanged, through `List` and `Routes` of another `Queue` open on the same path at the same time.
- R-5WN5-MF77: When `Open` cannot create a missing directory (for example because a path component is a regular file), it MUST return a nil `*Queue` and an error for which `errors.As` finds an `*OpenError` whose `Path` is the path given to `Open` and whose `Err` is non-nil.
- R-ZGIY-567Z: When `Open` cannot open or create the database file (for example because the path names an existing directory), it MUST return a nil `*Queue` and an error for which `errors.As` finds an `*OpenError` whose `Path` is the path given to `Open` and whose `Err` is non-nil.
- R-1UWS-9K90: When `Open` returns an `*OpenError` and no file existed at the path before, it MUST leave no database file at the path.
- R-5Z2Y-DYOL: When the path names an existing file that is not an SQLite database, `Open` MUST return an error for which `errors.As` finds an `*OpenError` with that `Path`, and MUST leave the file's bytes unchanged.
- R-60AU-RQFA: `(*OpenError).Error()` MUST return text containing `Path` and `Err.Error()`, and `(*OpenError).Unwrap()` MUST return `Err`.
- R-ZIYQ-WPPD: A `Queue` opened with the zero `Options` (nil `Now` and nil `Sleep`) MUST work for uncontended operations, using the real clock: the `Time` of an event it adds lies between `time.Now` read just before the `Add`, truncated to the second, and `time.Now` read just after it.
- R-62QN-J9WO: Every `Queue` operation and `Open` MUST read the clock only through `Options.Now`: every time it records (an event's `Time`, a take's `TakenAt`) and every busy deadline is derived from `Now`'s readings.
- R-1W4O-NBZP: When a writing operation (`Add`, `Take` with a waiting event routed to its agent, `SetRoute`, `RemoveRoute`, `SetDefault`, or `Open` on an existing file that holds no queue yet, such as an empty file) finds the database busy because another connection holds a write transaction on the file, it MUST wait by calling `Options.Sleep` and try again, and MUST succeed with its normal result if the other connection lets go before `BusyLimit` has elapsed by `Options.Now` since the operation began.
- R-1XCL-13QE: When the database stays held by another connection's write transaction until `BusyLimit` has elapsed by `Options.Now` since a writing operation (`Add`, `Take` with a waiting event routed to its agent, `SetRoute`, `RemoveRoute`, `SetDefault`, or `Open` on an existing file that holds no queue yet, such as an empty file) began, the operation MUST return an error for which `errors.Is(err, ErrBusy)` is true, and MUST NOT return it before that much time has elapsed by `Options.Now`.
- R-66EC-OL4R: An `Add`, `Take`, `SetRoute`, `RemoveRoute` or `SetDefault` that returns `ErrBusy` MUST have changed nothing: `List` and `Routes` afterwards show the queue exactly as before, and a `Take` that returns `ErrBusy` never calls fn.
- R-67M9-2CVG: Each duration a busy operation passes to `Options.Sleep` MUST be greater than zero and at most 100 milliseconds.
- R-1TOV-VSIB: A busy writing operation MUST wait only through `Options.Sleep`: with a `Sleep` that returns at once after advancing a fake `Now` by its argument, a writing operation against a database held by another connection's write transaction throughout returns `ErrBusy` after real elapsed time under 2 seconds for the whole operation.
- R-6A21-TWCU: An `Open` that returns `ErrBusy` MUST NOT return an `*OpenError` (`errors.As` finds none).
- R-6CHU-LFU8: `Add` MUST record one new waiting event with the given type, source and body, and return `New` true and an `Event` equal (`ID`, `Type`, `Source`, `Body`, and `Time` by `Equal`) to the one `List` then shows, when key is empty or no event of the same type was added with the same key.
- R-6DPQ-Z7KX: The `ID` of each event `Add` records MUST be one greater than the largest id the queue holds, or 1 when it holds none; ids are never reused, and an add that records nothing (a repeated key, an error) consumes no id.
- R-6EXN-CZBM: The `Time` of an event `Add` records MUST be a `Now` reading taken after the add got past any busy wait, converted to UTC and truncated (not rounded) to the whole second, with location `time.UTC`, whatever location and sub-second part `Now` returned.
- R-6G5J-QR2B: `Add` MUST store body and source as their exact bytes: `List` returns `Body` and `Source` byte-identical to what `Add` was given, including non-ASCII text and `<`, `>`, `&` and backslash escapes.
- R-6HDG-4IT0: When key is non-empty and an event of the same type was already added with a byte-identical key, waiting or taken, `Add` MUST record nothing, leave that event unchanged, and return the zero `AddResult` (`New` false, zero `Event`, empty `Agent`) with a nil error, whatever its source and body.
- R-6ILC-IAJP: A key MUST belong to its type: `Add` with a key already used under a different type records a new event.
- R-6JT8-W2AE: An `Add` with an empty key MUST never be treated as a repeat: the same type, source and body added twice without a key, or added without a key after a keyed add, records a new event each time.
- R-6L15-9U13: Keys MUST be compared as exact bytes: keys differing only in letter case or in trailing space are different keys.
- R-6M91-NLRS: The `Agent` in the `AddResult` of a new event MUST be the agent the event's type routes to at the moment of the add: the type's route when it has one, else the default when one is set, else the empty string.
- R-6NGY-1DIH: `Add` MUST NOT bind an event to an agent: the agent reported by `Add` has no effect on which `Take` later hands the event out.
- R-6OOU-F596: `Take` MUST mark taken by agent every event that is waiting when it runs and whose type routes to agent at that moment, where a type routes to the agent its route names, or to the default agent when the type has no route, and MUST mark no other event.
- R-6PWQ-SWZV: Types and agent names MUST be matched as exact bytes in routing and taking: `Take("Alpha")` takes nothing routed to `alpha`.
- R-6R4N-6OQK: An event whose type has no route while no default is set MUST stay waiting through every `Take`, whatever the agent, the empty string included.
- R-6SCJ-KGH9: All events one `Take` marks MUST share one `TakenAt`: a single `Now` reading taken after the take got past any busy wait, converted to UTC and truncated to the whole second, even when `Now` returns a different time on every call.
- R-ZP28-TKEU: `Take` MUST call fn exactly once for each event it marked, one event per call, in ascending id order.
- R-ZQA5-7C5J: Each `Event` `Take` passes to fn MUST equal the one `Add` recorded (`ID`, `Type`, `Source`, `Body`, and `Time` by `Equal`).
- R-ZRI1-L3W8: `Take` MUST call fn only after its marking has committed: while fn runs, `List` through another `Queue` on the same file shows every event of this take already taken by the agent.
- R-ZSPX-YVMX: `Take` MUST hold no transaction while fn runs: inside fn, `Add` through another `Queue` on the same file succeeds without calling that `Queue`'s `Options.Sleep`.
- R-6USC-BZYN: When fn returns an error, `Take` MUST stop calling fn and return an error for which `errors.Is` finds fn's error, and every event the take marked, handed to fn or not, MUST stay taken and never be handed out by a later `Take`.
- R-6X85-3JG1: `Take` MUST return nil, call fn never and change nothing when no waiting event routes to agent.
- R-6YG1-HB6Q: A taken event MUST never be handed out again: a second `Take` for the same agent, even with `Now` returning the same instant as for the first, hands out only events that were waiting when it ran, and the earlier events keep their `TakenBy` and `TakenAt`.
- R-6ZNX-V2XF: Every operation MUST keep every recorded event in the queue: none removes an event, and none returns a taken event to waiting.
- R-ZTXU-CNDM: `List` MUST call fn once for every event in the queue, waiting and taken, in ascending id order, one `Entry` per call, its `Event` equal to the one `Add` recorded with `Time` in location `time.UTC`, with `Taken` false and empty `TakenBy` and zero `TakenAt` for a waiting event, and `Taken` true, `TakenBy` the taking agent and `TakenAt` the take's time (UTC, whole second, location `time.UTC`) for a taken one.
- R-723Q-MMET: `List` MUST change nothing: an event it shows as waiting is handed out by the next `Take` for its agent.
- R-73BN-0E5I: When fn returns an error, `List` MUST stop calling fn and return an error for which `errors.Is` finds fn's error.
- R-ZV5Q-QF4B: `Take` MUST hand each event to fn as it reads it, so memory does not grow with the number of events: with 1,024 waiting events routed to the agent, each holding a 64 KiB body, `runtime.MemStats.HeapAlloc` read by `runtime.ReadMemStats` right after `runtime.GC` inside fn on the last event stays under 16 MiB.
- R-ZWDN-46V0: `List` MUST hand each event to fn as it reads it, so memory does not grow with the number of events: with 1,024 events, each holding a 64 KiB body, `runtime.MemStats.HeapAlloc` read by `runtime.ReadMemStats` right after `runtime.GC` inside fn on the last event stays under 16 MiB.
- R-75RF-RXMW: `SetRoute` MUST make typ route to agent, replacing any route typ had, so that `Routes` shows exactly one `Route` for typ, naming agent, and leaves the default and every other route unchanged.
- R-76ZC-5PDL: `RemoveRoute` MUST delete typ's route and leave the default and every other route unchanged, and when typ has no route it MUST return an error for which `errors.Is(err, ErrNoRoute)` is true, having changed nothing.
- R-7878-JH4A: `SetDefault` MUST make agent the default, replacing any earlier default, and leave every route unchanged.
- R-79F4-X8UZ: `Routes` MUST return the default agent in `Default` (empty when none is set) and one `Route` per routed type in `ByType`, sorted by `Type` in ascending byte order, and MUST change nothing.
- R-7AN1-B0LO: `SetRoute`, `RemoveRoute` and `SetDefault` MUST NOT change any event: `List` shows every event with the same fields and state before and after.
- R-7BUX-OSCD: The queue MUST NOT check type names, agent names, sources or keys: `SetRoute`, `SetDefault`, `Add` and `Take` accept any non-empty text, spaces and unknown types included, and store and match it as given.
- R-7D2U-2K32: Changing a type's route MUST move its waiting events to the new agent and leave its taken events with the agents that took them: after `SetRoute(t, "bravo")`, `Take("bravo")` hands out t's events that were waiting, `Take("alpha")` hands out none of them, and t's taken events keep their `TakenBy` and `TakenAt`.
- R-7EAQ-GBTR: Changing the default MUST move the waiting events of every type without a route to the new default and leave events of routed types and all taken events unchanged: after `SetDefault("charlie")`, `Take("charlie")` hands out the unrouted types' waiting events and none of a routed type's, and `Take` by the old default hands out none of them.
- R-7FIM-U3KG: Removing a type's route MUST move its waiting events to the default: after `RemoveRoute(t)`, `Take` by the default agent hands out t's waiting events.
- R-ZXLJ-HYLP: Concurrent `Add`s through separate `Queue` handles on one file, each opened with an `Options` whose `Now` never advances and whose `Sleep` only yields the processor (as `runtime.Gosched` does), MUST each succeed and land exactly once: after many goroutines each add events at once, `List` shows one event per add, with the ids 1 to N without gaps, each `AddResult` carrying a distinct id under which `List` shows that add's source and body.
- R-ZYTF-VQCE: Concurrent `Add`s with the same type and the same non-empty key through separate `Queue` handles on one file, each opened with an `Options` whose `Now` never advances and whose `Sleep` only yields the processor, MUST record exactly one event: exactly one returns `New` true and `List` shows exactly one event of that type.
- R-001C-9I33: An `Add` concurrent with a `Take` through separate `Queue` handles on one file, each opened with an `Options` whose `Now` never advances and whose `Sleep` only yields the processor, MUST be neither lost nor handed out twice: when a second `Take` for the same agent runs after both finished, the added event was handed out by exactly one of the two takes, and `List` shows it taken by that agent.
- R-0198-N9TS: Concurrent `Take`s through separate `Queue` handles on one file, for the same agent or different agents, each opened with an `Options` whose `Now` never advances and whose `Sleep` only yields the processor, MUST never hand out the same event twice: the events handed out by all of them together are exactly the events that were waiting for their agents, each handed out once, and each take's fn calls are in ascending id order.
- R-02H5-11KH: After `Close` returns nil, every other operation on that `Queue` MUST return a non-nil error.
- R-03P1-ETB6: After `Close` returns nil, the file MUST be released: `Add` through another `Queue` on the same file succeeds without calling that `Queue`'s `Options.Sleep`.
- R-04WX-SL1V: `Event.MarshalJSON` MUST return one JSON object with no trailing newline and exactly the members `id`, `type`, `source`, `time`, `body` in that order, with no whitespace outside `body`: `id` the decimal `ID`, `type` and `source` as JSON strings without HTML escaping (`<`, `>` and `&` appear as themselves), `time` the `Time` in UTC truncated to the whole second in the RFC 3339 form `YYYY-MM-DDTHH:MM:SSZ`, and `body` the bytes of `Body` verbatim, so the line is compact when `Body` is.
- R-7P9T-W9I0: `Event.MarshalJSON` MUST return an error, and no bytes, when `Body` is not valid JSON.
- R-J6FF-P5Q6: `Entry.MarshalJSON` MUST return one JSON object with no trailing newline and no whitespace outside `body`: the members of the embedded `Event`'s envelope in the same order and form, then, when `Taken` is false, `"state":"waiting"` and nothing else, whatever `TakenBy` and `TakenAt` hold; when `Taken` is true, `"state":"taken"`, then `taken_by` as `TakenBy` in a JSON string without HTML escaping, then `taken_at` as `TakenAt` in the same form as `time`.
- R-7RPM-NSZE: `Entry.MarshalJSON` MUST return an error, and no bytes, when the embedded `Event`'s `Body` is not valid JSON.
