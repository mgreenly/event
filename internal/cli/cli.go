// Package cli is the command line of event: every command's grammar, its
// output, its diagnostics and its exit code, behind the one entry point Run.
package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/mgreenly/event/internal/queue"
	"github.com/mgreenly/event/internal/types"
	"github.com/mgreenly/event/internal/version"
	"github.com/mgreenly/event/internal/wake"
)

// Deps carries everything the outside world provides to Run.
type Deps struct {
	Stdout, Stderr io.Writer
	Getenv         func(string) string
	Now            func() time.Time
	Sleep          func(time.Duration)
	Starter        wake.Starter
	Runner         wake.Runner
}

// Exit codes.
const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
)

// The detail lines of usage diagnostics.
const (
	usageDetail = "see 'event help' for usage"
	typesDetail = "see 'event types' for the known types"
	nameDetail  = "a name is one or more letters, digits, '.', '_' or '-'"
)

// The exit-1 diagnostics.
const (
	noStateDirLine  = "event: no state directory: set XDG_STATE_HOME or HOME"
	busyLine        = "event: the queue stayed busy for 10s"
	writeOutputLine = "event: cannot write the output"
	writeTakenLine  = "event: cannot write the taken events"
)

// errWrite reports that writing to Stdout failed.
var errWrite = errors.New("cannot write to stdout")

// Run runs the command line args, which exclude the program name, and
// returns the exit code.
func Run(args []string, d Deps) int {
	c := &command{d: d}
	if len(args) == 0 || slices.Contains(args, "--help") || slices.Contains(args, "-h") {
		return c.help()
	}

	first, rest := args[0], args[1:]
	switch {
	case first == "--version":
		if _, msg := parse("--version", rest, nil, false); msg != "" {
			return c.usage(msg)
		}
		return c.product(version.Version + "\n")
	case strings.HasPrefix(first, "-"):
		return c.usage(unknownOption(first))
	}

	switch first {
	case "help":
		if _, msg := parse("help", rest, nil, false); msg != "" {
			return c.usage(msg)
		}
		return c.help()
	case "types":
		return c.types(rest)
	case "type":
		return c.typ(rest)
	case "add":
		return c.add(rest)
	case "take":
		return c.take(rest)
	case "list":
		return c.list(rest)
	case "routes":
		return c.routes(rest)
	case "route":
		return c.route(rest)
	case "__wake":
		return c.wake(rest)
	}
	return c.usage("event: unknown command '" + escape(first) + "'")
}

// line is a command line after its options were read.
type line struct {
	args []string
	key  string
}

// parse reads the words after a command: its options, then its positional
// arguments, which must be exactly params. keyOption says whether the
// command defines --key. It returns the first usage diagnostic's first line,
// or "".
func parse(command string, words, params []string, keyOption bool) (line, string) {
	var l line
	i := 0
	for i < len(words) && strings.HasPrefix(words[i], "-") {
		w := words[i]
		if !keyOption || w != "--key" {
			return l, unknownOption(w)
		}
		if i+1 >= len(words) || words[i+1] == "" {
			return l, "event: option '--key' needs a value"
		}
		l.key = words[i+1]
		i += 2
	}
	l.args = words[i:]
	if len(l.args) < len(params) {
		return l, "event: missing " + params[len(l.args)] + " for '" + command + "'"
	}
	if len(l.args) > len(params) {
		return l, "event: unexpected argument '" + escape(l.args[len(params)]) + "' for '" + command + "'"
	}
	return l, ""
}

func unknownOption(word string) string {
	return "event: unknown option '" + escape(word) + "'"
}

// validName reports whether s is a valid agent or source name.
func validName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		switch {
		case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9',
			b == '.', b == '_', b == '-':
		default:
			return false
		}
	}
	return true
}

// escape writes caller text as a diagnostic line holds it: every byte below
// 0x20 and the byte 0x7F as \xHH, every other byte unchanged.
func escape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c == 0x7f {
			fmt.Fprintf(&b, `\x%02x`, c)
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// quote prefixes each line of text with "> ".
func quote(text string) string {
	var b strings.Builder
	for _, l := range strings.Split(text, "\n") {
		b.WriteString("> ")
		b.WriteString(l)
		b.WriteString("\n")
	}
	return b.String()
}

// command runs one command line against its Deps.
type command struct {
	d    Deps
	path string // the queue's path, once the command has worked it out
}

// write writes s to Stdout and reports whether it was written.
func (c *command) write(s []byte) bool {
	_, err := c.d.Stdout.Write(s)
	return err == nil
}

// diag writes a diagnostic to Stderr. A failure to write it cannot be
// reported anywhere.
func (c *command) diag(s string) {
	_, _ = io.WriteString(c.d.Stderr, s)
}

// usage reports a usage diagnostic.
func (c *command) usage(first string) int {
	c.diag(first + "\n\n" + usageDetail + "\n")
	return exitUsage
}

// fail reports a one-line exit-1 diagnostic.
func (c *command) fail(first string) int {
	c.diag(first + "\n")
	return exitFail
}

// product writes a command's whole output, reporting a failed write.
func (c *command) product(s string) int {
	if !c.write([]byte(s)) {
		return c.fail(writeOutputLine)
	}
	return exitOK
}

func (c *command) help() int {
	return c.product(Help)
}

// lookup finds the type a command names, reporting an unknown one.
func (c *command) lookup(name string) (types.Type, int, bool) {
	t, ok := types.Lookup(name)
	if !ok {
		c.diag("event: unknown type '" + escape(name) + "'\n\n" + typesDetail + "\n")
		return t, exitUsage, false
	}
	return t, exitOK, true
}

// checkAgent reports an invalid agent name.
func (c *command) checkAgent(agent string) (int, bool) {
	if !validName(agent) {
		c.diag("event: invalid agent name '" + escape(agent) + "'\n\n" + nameDetail + "\n")
		return exitUsage, false
	}
	return exitOK, true
}

// open opens the queue at the path the environment gives, reporting why it
// could not.
func (c *command) open() (*queue.Queue, int, bool) {
	path, err := queue.Path(c.d.Getenv)
	if err != nil {
		return nil, c.fail(noStateDirLine), false
	}
	c.path = path
	q, err := queue.Open(path, queue.Options{Now: c.d.Now, Sleep: c.d.Sleep})
	if err != nil {
		return nil, c.queueFailed(err), false
	}
	return q, exitOK, true
}

// queueFailed reports an error from the queue at c.path.
func (c *command) queueFailed(err error) int {
	var oe *queue.OpenError
	switch {
	case errors.As(err, &oe):
		c.diag("event: cannot open the queue at " + escape(oe.Path) + "\n\n" + quote(oe.Err.Error()))
		return exitFail
	case errors.Is(err, queue.ErrBusy):
		return c.fail(busyLine)
	}
	c.diag("event: cannot use the queue at " + escape(c.path) + "\n\n" + quote(err.Error()))
	return exitFail
}

// closeQueue releases the queue; nothing is left to report once a command
// has finished with it.
func closeQueue(q *queue.Queue) {
	_ = q.Close()
}

func (c *command) types(words []string) int {
	if _, msg := parse("types", words, nil, false); msg != "" {
		return c.usage(msg)
	}
	for _, t := range types.All() {
		if !c.write([]byte(t.Name + "\t" + t.Summary + "\n")) {
			return c.fail(writeOutputLine)
		}
	}
	return exitOK
}

func (c *command) typ(words []string) int {
	l, msg := parse("type", words, []string{"<name>"}, false)
	if msg != "" {
		return c.usage(msg)
	}
	t, code, ok := c.lookup(l.args[0])
	if !ok {
		return code
	}
	text := t.Describe()
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return c.product(text)
}

func (c *command) add(words []string) int {
	l, msg := parse("add", words, []string{"<type>", "<source>", "<body>"}, true)
	if msg != "" {
		return c.usage(msg)
	}
	t, code, ok := c.lookup(l.args[0])
	if !ok {
		return code
	}
	source := l.args[1]
	if !validName(source) {
		c.diag("event: invalid source '" + escape(source) + "'\n\n" + nameDetail + "\n")
		return exitUsage
	}
	body, err := t.Validate(l.args[2])
	if err != nil {
		c.diag("event: invalid body for " + escape(t.Name) + "\n\n" + err.Error() + "\n")
		return exitUsage
	}

	q, code, ok := c.open()
	if !ok {
		return code
	}
	defer closeQueue(q)

	res, err := q.Add(t.Name, source, l.key, body)
	if err != nil {
		return c.queueFailed(err)
	}
	if !res.New {
		return exitOK
	}
	if res.Agent != "" {
		// The wake-up's outcome changes nothing add reports.
		_ = c.d.Starter.Start(res.Agent)
	}
	envelope, err := res.Event.MarshalJSON()
	if err != nil || !c.write(append(envelope, '\n')) {
		return c.fail(writeOutputLine)
	}
	if res.Agent == "" {
		c.diag("event: no route for '" + escape(t.Name) + "' and no default route; the event waits until one is set\n")
	}
	return exitOK
}

func (c *command) take(words []string) int {
	l, msg := parse("take", words, []string{"<agent>"}, false)
	if msg != "" {
		return c.usage(msg)
	}
	agent := l.args[0]
	if code, ok := c.checkAgent(agent); !ok {
		return code
	}
	q, code, ok := c.open()
	if !ok {
		return code
	}
	defer closeQueue(q)

	err := q.Take(agent, func(e queue.Event) error {
		b, err := e.MarshalJSON()
		if err != nil || !c.write(append(b, '\n')) {
			return errWrite
		}
		return nil
	})
	if errors.Is(err, errWrite) {
		return c.fail(writeTakenLine)
	}
	if err != nil {
		return c.queueFailed(err)
	}
	return exitOK
}

func (c *command) list(words []string) int {
	if _, msg := parse("list", words, nil, false); msg != "" {
		return c.usage(msg)
	}
	q, code, ok := c.open()
	if !ok {
		return code
	}
	defer closeQueue(q)

	err := q.List(func(e queue.Entry) error {
		b, err := e.MarshalJSON()
		if err != nil || !c.write(append(b, '\n')) {
			return errWrite
		}
		return nil
	})
	if errors.Is(err, errWrite) {
		return c.fail(writeOutputLine)
	}
	if err != nil {
		return c.queueFailed(err)
	}
	return exitOK
}

func (c *command) routes(words []string) int {
	if _, msg := parse("routes", words, nil, false); msg != "" {
		return c.usage(msg)
	}
	q, code, ok := c.open()
	if !ok {
		return code
	}
	defer closeQueue(q)

	r, err := q.Routes()
	if err != nil {
		return c.queueFailed(err)
	}
	if r.Default != "" && !c.write([]byte("default "+r.Default+"\n")) {
		return c.fail(writeOutputLine)
	}
	for _, rt := range r.ByType {
		if !c.write([]byte(rt.Type + " " + rt.Agent + "\n")) {
			return c.fail(writeOutputLine)
		}
	}
	return exitOK
}

func (c *command) route(words []string) int {
	if len(words) == 0 {
		return c.usage("event: missing <subcommand> for 'route'")
	}
	// route defines no option of its own.
	if strings.HasPrefix(words[0], "-") {
		return c.usage(unknownOption(words[0]))
	}
	sub, rest := words[0], words[1:]
	switch sub {
	case "set":
		return c.routeSet(rest)
	case "remove":
		return c.routeRemove(rest)
	case "default":
		return c.routeDefault(rest)
	}
	return c.usage("event: unknown command 'route " + escape(sub) + "'")
}

func (c *command) routeSet(words []string) int {
	l, msg := parse("route set", words, []string{"<type>", "<agent>"}, false)
	if msg != "" {
		return c.usage(msg)
	}
	t, code, ok := c.lookup(l.args[0])
	if !ok {
		return code
	}
	agent := l.args[1]
	if code, ok := c.checkAgent(agent); !ok {
		return code
	}
	return c.change(func(q *queue.Queue) error { return q.SetRoute(t.Name, agent) })
}

func (c *command) routeRemove(words []string) int {
	l, msg := parse("route remove", words, []string{"<type>"}, false)
	if msg != "" {
		return c.usage(msg)
	}
	t, code, ok := c.lookup(l.args[0])
	if !ok {
		return code
	}
	return c.change(func(q *queue.Queue) error {
		err := q.RemoveRoute(t.Name)
		if errors.Is(err, queue.ErrNoRoute) {
			return errNoRoute{typ: t.Name}
		}
		return err
	})
}

func (c *command) routeDefault(words []string) int {
	l, msg := parse("route default", words, []string{"<agent>"}, false)
	if msg != "" {
		return c.usage(msg)
	}
	agent := l.args[0]
	if code, ok := c.checkAgent(agent); !ok {
		return code
	}
	return c.change(func(q *queue.Queue) error { return q.SetDefault(agent) })
}

// errNoRoute reports that route remove found no route for typ.
type errNoRoute struct {
	typ string
}

func (e errNoRoute) Error() string {
	return "event: no route for '" + escape(e.typ) + "'"
}

// change opens the queue and runs op on it; it writes no output.
func (c *command) change(op func(q *queue.Queue) error) int {
	q, code, ok := c.open()
	if !ok {
		return code
	}
	defer closeQueue(q)

	err := op(q)
	var nr errNoRoute
	if errors.As(err, &nr) {
		return c.fail(nr.Error())
	}
	if err != nil {
		return c.queueFailed(err)
	}
	return exitOK
}

func (c *command) wake(words []string) int {
	l, msg := parse("__wake", words, []string{"<agent>"}, false)
	if msg != "" {
		return c.usage(msg)
	}
	agent := l.args[0]
	if code, ok := c.checkAgent(agent); !ok {
		return code
	}
	// The send's outcome is nobody's to report: the wake-up runs detached.
	_ = wake.Send(c.d.Runner, wake.TempDir(c.d.Getenv), agent)
	return exitOK
}
