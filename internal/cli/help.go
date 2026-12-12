package cli

// Help is the program's help text, its only documentation. It is copy.
const Help = `event - record that something happened and hand it to the agent that owns it

event keeps a queue of events on this machine and hands each event to the
agent that owns its type, exactly once. This text is the program's only
documentation.

THE QUEUE

  The queue is one SQLite database file at $XDG_STATE_HOME/event/events.db,
  or $HOME/.local/state/event/events.db when XDG_STATE_HOME is unset, empty
  or not an absolute path. Commands that use the queue create it when it is
  missing. Any number of processes may use it at once; a command that finds
  it busy retries, and gives up after 10 seconds.

THE EVENT ENVELOPE

  Every event is printed as one line of JSON:

    {"id":1,"type":"<type>","source":"<source>","time":"<UTC time>","body":{...}}

  list adds "state" ("waiting" or "taken"), and for a taken event
  "taken_by" and "taken_at".

COMMANDS

  event help                  print this text (also --help or -h anywhere)
  event --version             print the version
  event types                 list the known event types
  event type <name>           describe one type: its fields and an example
  event add [--key <text>] <type> <source> <body>
                              record an event and print its envelope
  event take <agent>          take every event waiting for the agent
  event list                  print every event in the queue with its state
  event routes                print the default route and every route
  event route set <type> <agent>
                              route a type to an agent
  event route remove <type>   remove a type's route
  event route default <agent> route every type without a route to the agent

  Options come before the arguments. Agent and source names are one or more
  letters, digits, '.', '_' or '-'.

ADD

  The body must be a JSON object the type accepts; it is recorded without its
  spacing. With --key, an add whose type and key were already used records
  nothing and prints nothing. When the event's type routes to an agent, add
  starts a background wake-up that tells the agent, if it is running, that
  events are waiting. An event no route owns waits until a route or a default
  route is set, and add warns about it.

TAKE

  take marks every waiting event routed to the agent as taken and prints
  each, oldest first. Each event is taken exactly once. Routes are looked up
  when events are taken: a type's route, else the default route.

EXIT CODES

  0  success
  1  the command was well-formed but could not be done
  2  the command line is wrong; nothing was changed

Run 'event types' and 'event type <name>' to learn the types.
`
