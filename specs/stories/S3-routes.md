# Stories — routes

The route table: which agent owns each type, and the default route that names the agent for every type that has no route of its own. The table lives in the queue's database and changes only through `event route set`, `event route remove` and `event route default`; `event routes` reads it. A route maps one known type to one agent name; an agent name is one or more letters, digits, `.`, `_` or `-`, and the program checks only that shape, never whether such an agent exists. A fresh database has no routes and no default, and no default agent is compiled into the program. Routes are looked up when an agent takes, not stamped on an event when it is added, so changing a route or the default moves that type's waiting events to the new agent and leaves taken events alone; the stories that show that are in the take group. Every command here opens the queue as the bootstrap group describes. The checks run in order, the command line (options, missing and extra arguments), then the type, then the agent name, and the first failure is the one reported. On exit 2 nothing has changed.

## An operator sets the default route at installation

Installation names the agent that receives every type no route names. It is set by command; there is no default until it is.

Command:

```
$ event route default alpha
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- The queue has no default route.

Postconditions:

- The default route names `alpha`.

## An operator replaces the default route

Setting the default when one is already set replaces it. There is no command that unsets the default.

Command:

```
$ event route default bravo
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- The default route names `alpha`.

Postconditions:

- The default route names `bravo`. `alpha` is no longer the default.

## An operator routes a type to an agent

Command:

```
$ event route set file.arrived bravo
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- `file.arrived` has no route.

Postconditions:

- `file.arrived` routes to `bravo`.

## An operator repoints a type to another agent

Setting a route for a type that already has one replaces it; a type has at most one route.

Command:

```
$ event route set file.arrived charlie
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- `file.arrived` routes to `bravo`.

Postconditions:

- `file.arrived` routes to `charlie`, and only to `charlie`.

## An operator removes a type's route

Once its route is removed, the type falls to the default route, if one is set.

Command:

```
$ event route remove file.arrived
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- `file.arrived` routes to `charlie`.

Postconditions:

- `file.arrived` has no route. The default route is unchanged.

## An operator removes a route that does not exist

The type is known but has no route, so there is nothing to remove.

Command:

```
$ event route remove file.arrived
```

Output:

```
event: no route for 'file.arrived'
```

Exits 1. The line is on stderr; stdout is empty.

Preconditions:

- `file.arrived` has no route.

Postconditions:

- Nothing has changed.

## An operator reads the route table

The table prints as text, one entry per line, fields separated by a single space: first `default <agent>` when a default is set, then `<type> <agent>` for each route, sorted by type. Only `file.arrived` exists today, so a full table has at most two lines.

Command:

```
$ event routes
```

Output:

```
default alpha
file.arrived bravo
```

Exits 0. The text is on stdout; stderr is empty.

Preconditions:

- The default route names `alpha`.
- `file.arrived` routes to `bravo`.

Postconditions:

- Nothing has changed.

## An operator reads a route table with only a default

With no route set, only the default line prints.

Command:

```
$ event routes
```

Output:

```
default alpha
```

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- The default route names `alpha`.
- No type has a route.

Postconditions:

- Nothing has changed.

## An operator reads a route table with routes but no default

The `default` line is absent when no default is set.

Command:

```
$ event routes
```

Output:

```
file.arrived bravo
```

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- No default route is set.
- `file.arrived` routes to `bravo`.

Postconditions:

- Nothing has changed.

## An operator reads an empty route table

Command:

```
$ event routes
```

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- The queue has no routes and no default route, as a fresh database has.

Postconditions:

- Nothing has changed.

## An operator routes a type the program does not know

Only the types compiled into the program can be routed.

Command:

```
$ event route set file.vanished bravo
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

- Nothing has changed.

## An operator removes the route of a type the program does not know

An unknown type is a wrong command line, not a missing route.

Command:

```
$ event route remove file.vanished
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

- Nothing has changed.

## An operator gives an invalid agent name

The same check applies to the agent of `route set` and of `route default`.

Command:

```
$ event route set file.arrived 'alpha bravo'
```

```
$ event route default 'alpha bravo'
```

Output:

```
event: invalid agent name 'alpha bravo'

a name is one or more letters, digits, '.', '_' or '-'
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any route table.

Postconditions:

- Nothing has changed.

## An operator gives route no subcommand

Command:

```
$ event route
```

Output:

```
event: missing <subcommand> for 'route'

see 'event help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any route table.

Postconditions:

- Nothing has changed.

## An operator mistypes a route subcommand

The error names the command as `route` followed by the word given.

Command:

```
$ event route clear
```

Output:

```
event: unknown command 'route clear'

see 'event help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any route table.

Postconditions:

- Nothing has changed.

## An operator leaves out an argument of a route subcommand

The error names the first missing argument and the subcommand it belongs to.

Command:

```
$ event route set
```

```
$ event route set file.arrived
```

```
$ event route remove
```

```
$ event route default
```

Output, in the order of the commands above:

```
event: missing <type> for 'route set'

see 'event help' for usage
```

```
event: missing <agent> for 'route set'

see 'event help' for usage
```

```
event: missing <type> for 'route remove'

see 'event help' for usage
```

```
event: missing <agent> for 'route default'

see 'event help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any route table.

Postconditions:

- Nothing has changed.

## An operator gives a routes command an extra argument

The error names the first extra argument and the command it was given to. An option-looking word after the arguments is an extra argument too.

Command:

```
$ event routes all
```

```
$ event route set file.arrived bravo charlie
```

```
$ event route remove file.arrived bravo
```

```
$ event route default alpha bravo
```

Output, in the order of the commands above:

```
event: unexpected argument 'all' for 'routes'

see 'event help' for usage
```

```
event: unexpected argument 'charlie' for 'route set'

see 'event help' for usage
```

```
event: unexpected argument 'bravo' for 'route remove'

see 'event help' for usage
```

```
event: unexpected argument 'bravo' for 'route default'

see 'event help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- Any route table.

Postconditions:

- Nothing has changed.
