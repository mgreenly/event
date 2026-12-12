package queue_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mgreenly/event/internal/queue"
)

// writer is one writing operation, run against a queue prepared by setup
// on a path, checked by ok when it succeeds.
type writer struct {
	name string
	// run performs the operation on the file at path with opts and
	// returns its error; for Open it opens path itself.
	run func(t *testing.T, path string, opts queue.Options) error
	// prepare readies path before the holder takes the file.
	prepare func(t *testing.T, path string)
	// ok checks the normal result after a successful run.
	ok func(t *testing.T, path string)
}

func prepareQueue(t *testing.T, path string) {
	t.Helper()
	q, err := queue.Open(path, noSleep(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := q.SetRoute("routed", "alpha"); err != nil {
		t.Fatal(err)
	}
	add(t, q, "routed", "s", "", `{"n":1}`)
	if err := q.Close(); err != nil {
		t.Fatal(err)
	}
}

// onQueue opens path with opts, runs op on the queue, and closes it.
func onQueue(op func(q *queue.Queue) error) func(t *testing.T, path string, opts queue.Options) error {
	return func(t *testing.T, path string, opts queue.Options) error {
		t.Helper()
		q, err := queue.Open(path, opts)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		defer func() { _ = q.Close() }()
		return op(q)
	}
}

// reopened opens path uncontended for checking.
func reopened(t *testing.T, path string) *queue.Queue {
	t.Helper()
	return open(t, path, noSleep(t))
}

var taken []queue.Event

func writers() []writer {
	return []writer{
		{
			name:    "Add",
			prepare: prepareQueue,
			run: onQueue(func(q *queue.Queue) error {
				_, err := q.Add("new", "s", "", `{"n":2}`)
				return err
			}),
			ok: func(t *testing.T, path string) {
				es := list(t, reopened(t, path))
				if len(es) != 2 || es[1].Type != "new" {
					t.Errorf("after Add: %+v", es)
				}
			},
		},
		{
			name:    "Take",
			prepare: prepareQueue,
			run: onQueue(func(q *queue.Queue) error {
				taken = nil
				return q.Take("alpha", func(e queue.Event) error {
					taken = append(taken, e)
					return nil
				})
			}),
			ok: func(t *testing.T, path string) {
				es := list(t, reopened(t, path))
				if len(taken) != 1 || len(es) != 1 || !es[0].Taken || es[0].TakenBy != "alpha" {
					t.Errorf("after Take: handed %+v, list %+v", taken, es)
				}
			},
		},
		{
			name:    "SetRoute",
			prepare: prepareQueue,
			run:     onQueue(func(q *queue.Queue) error { return q.SetRoute("other", "bravo") }),
			ok: func(t *testing.T, path string) {
				r := routes(t, reopened(t, path))
				if len(r.ByType) != 2 || r.ByType[0] != (queue.Route{Type: "other", Agent: "bravo"}) {
					t.Errorf("after SetRoute: %+v", r)
				}
			},
		},
		{
			name:    "RemoveRoute",
			prepare: prepareQueue,
			run:     onQueue(func(q *queue.Queue) error { return q.RemoveRoute("routed") }),
			ok: func(t *testing.T, path string) {
				if r := routes(t, reopened(t, path)); len(r.ByType) != 0 {
					t.Errorf("after RemoveRoute: %+v", r)
				}
			},
		},
		{
			name:    "SetDefault",
			prepare: prepareQueue,
			run:     onQueue(func(q *queue.Queue) error { return q.SetDefault("charlie") }),
			ok: func(t *testing.T, path string) {
				if r := routes(t, reopened(t, path)); r.Default != "charlie" {
					t.Errorf("after SetDefault: %+v", r)
				}
			},
		},
		{
			name: "Open on an empty file",
			prepare: func(t *testing.T, path string) {
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			},
			run: func(_ *testing.T, path string, opts queue.Options) error {
				q, err := queue.Open(path, opts)
				if err == nil {
					_ = q.Close()
				}
				return err
			},
			ok: func(t *testing.T, path string) {
				q := reopened(t, path)
				add(t, q, "t", "s", "", "{}")
				if es := list(t, q); len(es) != 1 {
					t.Errorf("after Open: %+v", es)
				}
			},
		},
	}
}

func TestBusyWaitThenSucceed(t *testing.T) {
	// R-1W4O-NBZP
	for _, w := range writers() {
		t.Run(w.name, func(t *testing.T) {
			path := dbPath(t)
			w.prepare(t, path)
			h := hold(t, path)
			c := newClock(base)
			c.afterSleep = func(elapsed time.Duration) {
				if elapsed >= queue.BusyLimit-time.Second {
					h.release()
				}
			}
			if err := w.run(t, path, c.options()); err != nil {
				t.Fatalf("%s after the holder let go: %v", w.name, err)
			}
			if c.sleepCount() == 0 {
				t.Errorf("%s never waited through Sleep", w.name)
			}
			w.ok(t, path)
		})
	}
}

func TestBusyGivesUp(t *testing.T) {
	for _, w := range writers() {
		t.Run(w.name, func(t *testing.T) {
			path := dbPath(t)
			w.prepare(t, path)
			var before []queue.Entry
			var beforeRoutes queue.Routes
			if w.name != "Open on an empty file" {
				q := open(t, path, noSleep(t))
				before, beforeRoutes = list(t, q), routes(t, q)
				_ = q.Close()
			}
			h := hold(t, path)
			c := newClock(base)
			called := false
			var err error
			realStart := time.Now()
			if w.name == "Take" {
				err = onQueue(func(q *queue.Queue) error {
					return q.Take("alpha", func(queue.Event) error { called = true; return nil })
				})(t, path, c.options())
			} else {
				err = w.run(t, path, c.options())
			}
			realElapsed := time.Since(realStart)
			fakeElapsed := c.current().Sub(base)

			// R-1XCL-13QE
			if !errors.Is(err, queue.ErrBusy) {
				t.Fatalf("%s held throughout: err = %v, want ErrBusy", w.name, err)
			}
			if fakeElapsed < queue.BusyLimit {
				t.Errorf("%s gave up after %v by Now, before BusyLimit", w.name, fakeElapsed)
			}

			// R-67M9-2CVG
			c.mu.Lock()
			for _, d := range c.sleeps {
				if d <= 0 || d > 100*time.Millisecond {
					t.Errorf("Sleep(%v) outside (0, 100ms]", d)
				}
			}
			c.mu.Unlock()

			// R-1TOV-VSIB
			if realElapsed >= 2*time.Second {
				t.Errorf("%s took %v of real time", w.name, realElapsed)
			}

			// R-6A21-TWCU
			if w.name == "Open on an empty file" {
				var oe *queue.OpenError
				if errors.As(err, &oe) {
					t.Errorf("busy Open returned an *OpenError: %v", err)
				}
				return
			}

			// R-66EC-OL4R
			h.release()
			q := open(t, path, noSleep(t))
			sameEntries(t, list(t, q), before)
			sameRoutes(t, routes(t, q), beforeRoutes)
			if called {
				t.Error("a busy Take called fn")
			}
		})
	}
}

func TestClockOnlyThroughNow(t *testing.T) {
	// R-62QN-J9WO
	far := time.Date(1999, 12, 31, 23, 59, 58, 750_000_000, time.FixedZone("x", -7*3600))
	c := newClock(far)
	path := dbPath(t)
	q := open(t, path, c.options())
	if err := q.SetDefault("a"); err != nil {
		t.Fatal(err)
	}
	r := add(t, q, "t", "s", "", "{}")
	want := far.UTC().Truncate(time.Second)
	if !r.Event.Time.Equal(want) {
		t.Errorf("event Time %v, want %v", r.Event.Time, want)
	}
	take(t, q, "a")
	if es := list(t, q); len(es) != 1 || !es[0].TakenAt.Equal(want) {
		t.Errorf("TakenAt %+v, want %v", es, want)
	}

	// The busy deadline follows Now: with Sleep advancing Now, the
	// operation gives up once BusyLimit has passed on the fake clock, long
	// before that much real time.
	h := hold(t, path)
	defer h.release()
	startFake := c.current()
	if _, err := q.Add("t", "s", "", "{}"); !errors.Is(err, queue.ErrBusy) {
		t.Fatalf("Add = %v, want ErrBusy", err)
	}
	if got := c.current().Sub(startFake); got < queue.BusyLimit || got > queue.BusyLimit+time.Second {
		t.Errorf("gave up after %v by Now, want about BusyLimit", got)
	}
}
