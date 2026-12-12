package cli_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/mgreenly/event/internal/cli"
	"github.com/mgreenly/event/internal/queue"
)

// base is the instant the fake clock starts at.
var base = time.Date(2026, 1, 5, 9, 30, 0, 0, time.UTC)

// pathBody is a body file.arrived accepts.
const pathBody = `{"path":"/data/inbox/scan-0001.pdf"}`

// usageDiag is the whole stderr of a usage diagnostic with the given first
// line.
func usageDiag(first string) string {
	return first + "\n\nsee 'event help' for usage\n"
}

// clock is a fake Now and Sleep: Sleep advances Now by its argument and
// returns at once.
type clock struct {
	mu     sync.Mutex
	t      time.Time
	slept  time.Duration
	sleeps int
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Sleep(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
	c.slept += d
	c.sleeps++
}

func (c *clock) sleepTotal() (int, time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sleeps, c.slept
}

// starter records the agents Start is called with.
type starter struct {
	mu      sync.Mutex
	agents  []string
	err     error
	onStart func(agent string)
}

func (s *starter) Start(agent string) error {
	if s.onStart != nil {
		s.onStart(agent)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.agents = append(s.agents, agent)
	return s.err
}

func (s *starter) calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.agents)
}

// call is one call a runner received.
type call struct {
	dir, name string
	args      []string
}

// runner records its calls and answers each with respond, or with nothing
// when respond is nil.
type runner struct {
	mu      sync.Mutex
	got     []call
	respond func(c call) ([]byte, error)
}

func (r *runner) Run(_ context.Context, dir, name string, args ...string) ([]byte, error) {
	c := call{dir: dir, name: name, args: slices.Clone(args)}
	r.mu.Lock()
	r.got = append(r.got, c)
	r.mu.Unlock()
	if r.respond == nil {
		return nil, nil
	}
	return r.respond(c)
}

func (r *runner) calls() []call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.got)
}

// failWriter accepts its first ok writes and fails every later one,
// counting every write attempted.
type failWriter struct {
	ok    int
	tries int
	buf   bytes.Buffer
}

func (w *failWriter) Write(p []byte) (int, error) {
	w.tries++
	if w.tries <= w.ok {
		return w.buf.Write(p)
	}
	return 0, errors.New("no space left on device")
}

// env is a temporary home: an environment, a clock, a starter and a runner.
type env struct {
	t       *testing.T
	root    string
	vars    map[string]string
	clock   *clock
	starter *starter
	runner  *runner
}

func newEnv(t *testing.T) *env {
	t.Helper()
	root := t.TempDir()
	tmp := filepath.Join(root, "tmp")
	if err := os.Mkdir(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	return &env{
		t:    t,
		root: root,
		vars: map[string]string{
			"HOME":           filepath.Join(root, "home"),
			"XDG_STATE_HOME": filepath.Join(root, "state"),
			"TMPDIR":         tmp,
		},
		clock:   &clock{t: base},
		starter: &starter{},
		runner:  &runner{},
	}
}

func (e *env) getenv(name string) string { return e.vars[name] }

func (e *env) deps(stdout, stderr io.Writer) cli.Deps {
	return cli.Deps{
		Stdout:  stdout,
		Stderr:  stderr,
		Getenv:  e.getenv,
		Now:     e.clock.Now,
		Sleep:   e.clock.Sleep,
		Starter: e.starter,
		Runner:  e.runner,
	}
}

// result is what one Run wrote and returned.
type result struct {
	stdout, stderr string
	code           int
}

func (e *env) run(args ...string) result {
	var out, errOut bytes.Buffer
	code := cli.Run(args, e.deps(&out, &errOut))
	return result{stdout: out.String(), stderr: errOut.String(), code: code}
}

// runTo runs args with w as Stdout and returns Stderr and the exit code.
func (e *env) runTo(w io.Writer, args ...string) (string, int) {
	var errOut bytes.Buffer
	code := cli.Run(args, e.deps(w, &errOut))
	return errOut.String(), code
}

// mustRun runs args and fails the test unless it exits 0.
func (e *env) mustRun(args ...string) result {
	e.t.Helper()
	r := e.run(args...)
	if r.code != 0 {
		e.t.Fatalf("Run(%q) = %d, stderr %q", args, r.code, r.stderr)
	}
	return r
}

// stateDir is the directory XDG_STATE_HOME names.
func (e *env) stateDir() string { return e.vars["XDG_STATE_HOME"] }

// stateExists reports whether the state directory exists.
func (e *env) stateExists() bool {
	_, err := os.Stat(e.stateDir())
	return err == nil
}

func (e *env) dbPath() string {
	e.t.Helper()
	p, err := queue.Path(e.getenv)
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

// open opens the queue directly, for preparing and inspecting it.
func (e *env) open() *queue.Queue {
	e.t.Helper()
	q, err := queue.Open(e.dbPath(), queue.Options{
		Now:   func() time.Time { return base },
		Sleep: func(time.Duration) { runtime.Gosched() },
	})
	if err != nil {
		e.t.Fatalf("queue.Open: %v", err)
	}
	return q
}

// with runs fn on the queue opened directly.
func (e *env) with(fn func(q *queue.Queue) error) {
	e.t.Helper()
	q := e.open()
	defer func() { _ = q.Close() }()
	if err := fn(q); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) entries() []queue.Entry {
	e.t.Helper()
	var out []queue.Entry
	e.with(func(q *queue.Queue) error {
		return q.List(func(en queue.Entry) error {
			out = append(out, en)
			return nil
		})
	})
	return out
}

func (e *env) routeTable() queue.Routes {
	e.t.Helper()
	var r queue.Routes
	e.with(func(q *queue.Queue) error {
		var err error
		r, err = q.Routes()
		return err
	})
	return r
}

// snapshot is the queue's whole state as text, for comparing.
func (e *env) snapshot() string {
	e.t.Helper()
	var b bytes.Buffer
	for _, en := range e.entries() {
		j, err := en.MarshalJSON()
		if err != nil {
			e.t.Fatal(err)
		}
		b.Write(j)
		b.WriteByte('\n')
	}
	r := e.routeTable()
	b.WriteString("default=" + r.Default + "\n")
	for _, rt := range r.ByType {
		b.WriteString(rt.Type + "=" + rt.Agent + "\n")
	}
	return b.String()
}

// envelope is an event's envelope line as take and add print it.
func envelope(t *testing.T, ev queue.Event) string {
	t.Helper()
	j, err := ev.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	return string(j) + "\n"
}

// hold makes another connection hold the queue's write lock, as another
// writer would, until the returned release is called or the test ends.
func (e *env) hold() func() {
	e.t.Helper()
	e.with(func(*queue.Queue) error { return nil }) // the queue exists
	db, err := sql.Open("sqlite", "file:"+e.dbPath()+"?_pragma=busy_timeout(0)")
	if err != nil {
		e.t.Fatal(err)
	}
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		e.t.Fatal(err)
	}
	var once sync.Once
	release := func() {
		once.Do(func() {
			_, _ = conn.ExecContext(ctx, "ROLLBACK")
			_ = conn.Close()
			_ = db.Close()
		})
	}
	e.t.Cleanup(release)
	return release
}

// checkUntouched fails the test when the starter or the runner was called.
func (e *env) checkUntouched() {
	e.t.Helper()
	if got := e.starter.calls(); len(got) != 0 {
		e.t.Errorf("Starter called with %q", got)
	}
	if got := e.runner.calls(); len(got) != 0 {
		e.t.Errorf("Runner called: %+v", got)
	}
}
