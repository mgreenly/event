package queue_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/mgreenly/event/internal/queue"
)

// clock is a fake Now and Sleep: Sleep advances Now by its argument and
// returns at once, and afterSleep, when set, runs after each Sleep.
type clock struct {
	mu         sync.Mutex
	t          time.Time
	step       time.Duration // added to t after every Now reading
	sleeps     []time.Duration
	readings   []time.Time
	afterSleep func(elapsed time.Duration)
	start      time.Time
}

func newClock(t time.Time) *clock {
	return &clock{t: t, start: t}
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.t
	c.readings = append(c.readings, r)
	c.t = c.t.Add(c.step)
	return r
}

func (c *clock) Sleep(d time.Duration) {
	c.mu.Lock()
	c.sleeps = append(c.sleeps, d)
	c.t = c.t.Add(d)
	elapsed := c.t.Sub(c.start)
	after := c.afterSleep
	c.mu.Unlock()
	if after != nil {
		after(elapsed)
	}
}

func (c *clock) current() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) sleepCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.sleeps)
}

func (c *clock) options() queue.Options {
	return queue.Options{Now: c.Now, Sleep: c.Sleep}
}

// base is the instant fake clocks start at.
var base = time.Date(2024, 3, 4, 5, 6, 7, 0, time.UTC)

// noSleep is an Options whose clock never moves and whose Sleep fails the
// test.
func noSleep(t *testing.T) queue.Options {
	t.Helper()
	return queue.Options{
		Now: func() time.Time { return base },
		Sleep: func(time.Duration) {
			t.Error("Sleep called on an uncontended queue")
		},
	}
}

// yielding is an Options whose Now never advances and whose Sleep only
// yields the processor.
func yielding() queue.Options {
	return queue.Options{
		Now:   func() time.Time { return base },
		Sleep: func(time.Duration) { runtime.Gosched() },
	}
}

func dbPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "state", "event", "events.db")
}

func open(t *testing.T, path string, opts queue.Options) *queue.Queue {
	t.Helper()
	q, err := queue.Open(path, opts)
	if err != nil {
		t.Fatalf("Open(%q): %v", path, err)
	}
	t.Cleanup(func() { _ = q.Close() })
	return q
}

func newQueue(t *testing.T) (*queue.Queue, string) {
	t.Helper()
	path := dbPath(t)
	return open(t, path, noSleep(t)), path
}

func add(t *testing.T, q *queue.Queue, typ, source, key, body string) queue.AddResult {
	t.Helper()
	r, err := q.Add(typ, source, key, body)
	if err != nil {
		t.Fatalf("Add(%q, %q, %q, %q): %v", typ, source, key, body, err)
	}
	return r
}

func list(t *testing.T, q *queue.Queue) []queue.Entry {
	t.Helper()
	var out []queue.Entry
	if err := q.List(func(e queue.Entry) error {
		out = append(out, e)
		return nil
	}); err != nil {
		t.Fatalf("List: %v", err)
	}
	return out
}

func take(t *testing.T, q *queue.Queue, agent string) []queue.Event {
	t.Helper()
	var out []queue.Event
	if err := q.Take(agent, func(e queue.Event) error {
		out = append(out, e)
		return nil
	}); err != nil {
		t.Fatalf("Take(%q): %v", agent, err)
	}
	return out
}

func routes(t *testing.T, q *queue.Queue) queue.Routes {
	t.Helper()
	r, err := q.Routes()
	if err != nil {
		t.Fatalf("Routes: %v", err)
	}
	return r
}

func ids(events []queue.Event) []int64 {
	out := []int64{}
	for _, e := range events {
		out = append(out, e.ID)
	}
	return out
}

func sameEvent(a, b queue.Event) bool {
	return a.ID == b.ID && a.Type == b.Type && a.Source == b.Source &&
		a.Body == b.Body && a.Time.Equal(b.Time)
}

// flatEntry is an Entry with its times as instants, comparable with ==.
type flatEntry struct {
	ID                    int64
	Type, Source, Body    string
	Time                  int64
	Taken                 bool
	TakenBy               string
	TakenAt               int64
	TakenAtZero, TimeZero bool
}

func flatten(es []queue.Entry) []flatEntry {
	out := []flatEntry{}
	for _, e := range es {
		out = append(out, flatEntry{
			ID: e.ID, Type: e.Type, Source: e.Source, Body: e.Body,
			Time: e.Time.UnixNano(), TimeZero: e.Time.IsZero(),
			Taken: e.Taken, TakenBy: e.TakenBy,
			TakenAt: e.TakenAt.UnixNano(), TakenAtZero: e.TakenAt.IsZero(),
		})
	}
	return out
}

func sameEntries(t *testing.T, got, want []queue.Entry) {
	t.Helper()
	if g, w := flatten(got), flatten(want); !reflect.DeepEqual(g, w) {
		t.Errorf("entries:\ngot  %+v\nwant %+v", g, w)
	}
}

func sameRoutes(t *testing.T, got, want queue.Routes) {
	t.Helper()
	if got.Default != want.Default || len(got.ByType) != len(want.ByType) ||
		(len(got.ByType) > 0 && !reflect.DeepEqual(got.ByType, want.ByType)) {
		t.Errorf("routes: got %+v, want %+v", got, want)
	}
}

// holder is another connection on the queue file holding a write
// transaction, standing in for another process.
type holder struct {
	db   *sql.DB
	conn *sql.Conn
	once sync.Once
}

// hold opens path with the sqlite driver and begins an immediate
// transaction on it.
func hold(t *testing.T, path string) *holder {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(0)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("Conn: %v", err)
	}
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		t.Fatalf("BEGIN IMMEDIATE: %v", err)
	}
	h := &holder{db: db, conn: conn}
	t.Cleanup(h.release)
	return h
}

// release ends the transaction and closes the connection.
func (h *holder) release() {
	h.once.Do(func() {
		_, _ = h.conn.ExecContext(context.Background(), "ROLLBACK")
		_ = h.conn.Close()
		_ = h.db.Close()
	})
}
