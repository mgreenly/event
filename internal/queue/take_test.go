package queue_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/mgreenly/event/internal/queue"
)

// routedQueue has t1 routed to alpha, t2 routed to bravo, default charlie,
// and events of t1, t2 and t3 (unrouted) interleaved.
func routedQueue(t *testing.T) (*queue.Queue, string) {
	t.Helper()
	q, path := newQueue(t)
	if err := q.SetRoute("t1", "alpha"); err != nil {
		t.Fatal(err)
	}
	if err := q.SetRoute("t2", "bravo"); err != nil {
		t.Fatal(err)
	}
	if err := q.SetDefault("charlie"); err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{"t1", "t2", "t3", "t1", "t3", "t2", "t1"} {
		add(t, q, typ, "s-"+typ, "", `{"type":"`+typ+`"}`)
	}
	return q, path
}

func TestTake(t *testing.T) {
	t.Run("marks exactly the events routed to the agent", func(t *testing.T) {
		// R-6OOU-F596
		q, _ := routedQueue(t)
		cases := []struct {
			agent string
			want  []int64
		}{
			{"alpha", []int64{1, 4, 7}},
			{"charlie", []int64{3, 5}},
			{"bravo", []int64{2, 6}},
		}
		for _, c := range cases {
			take(t, q, c.agent)
			marked := []int64{}
			for _, e := range list(t, q) {
				if e.Taken && e.TakenBy == c.agent {
					marked = append(marked, e.ID)
				}
			}
			if !reflect.DeepEqual(marked, c.want) {
				t.Errorf("Take(%q) marked %v, want %v", c.agent, marked, c.want)
			}
		}
	})

	t.Run("exact bytes", func(t *testing.T) {
		// R-6PWQ-SWZV
		q, _ := newQueue(t)
		if err := q.SetRoute("Type", "alpha"); err != nil {
			t.Fatal(err)
		}
		if err := q.SetDefault("dflt"); err != nil {
			t.Fatal(err)
		}
		add(t, q, "type", "s", "", "{}")
		add(t, q, "Type", "s", "", "{}")
		if got := take(t, q, "Alpha"); len(got) != 0 {
			t.Errorf("Take(Alpha) took %v", ids(got))
		}
		if got := take(t, q, "alpha "); len(got) != 0 {
			t.Errorf("Take(\"alpha \") took %v", ids(got))
		}
		if got := take(t, q, "alpha"); !reflect.DeepEqual(ids(got), []int64{2}) {
			t.Errorf("Take(alpha) took %v, want [2]", ids(got))
		}
		if got := take(t, q, "dflt"); !reflect.DeepEqual(ids(got), []int64{1}) {
			t.Errorf("Take(dflt) took %v, want [1]", ids(got))
		}
	})

	t.Run("unrouted without default stays waiting", func(t *testing.T) {
		// R-6R4N-6OQK
		q, _ := newQueue(t)
		if err := q.SetRoute("routed", "alpha"); err != nil {
			t.Fatal(err)
		}
		add(t, q, "loose", "s", "", "{}")
		for _, agent := range []string{"alpha", "bravo", ""} {
			if got := take(t, q, agent); len(got) != 0 {
				t.Errorf("Take(%q) took %v", agent, ids(got))
			}
		}
		if es := list(t, q); es[0].Taken {
			t.Error("unrouted event was taken")
		}
	})

	t.Run("one TakenAt per take", func(t *testing.T) {
		// R-6SCJ-KGH9
		zone := time.FixedZone("minus", -3*3600)
		c := newClock(time.Date(2024, 1, 2, 3, 4, 5, 600_000_000, zone))
		c.step = 1300 * time.Millisecond
		path := dbPath(t)
		q := open(t, path, c.options())
		if err := q.SetDefault("a"); err != nil {
			t.Fatal(err)
		}
		for range 5 {
			add(t, q, "t", "s", "", "{}")
		}
		h := hold(t, path)
		c.afterSleep = func(elapsed time.Duration) {
			if elapsed >= 3*time.Second {
				h.release()
			}
		}
		c.mu.Lock()
		c.readings = nil
		c.mu.Unlock()
		take(t, q, "a")

		c.mu.Lock()
		readings := append([]time.Time(nil), c.readings...)
		c.mu.Unlock()
		var at time.Time
		for i, e := range list(t, q) {
			if i == 0 {
				at = e.TakenAt
			}
			if !e.TakenAt.Equal(at) {
				t.Errorf("event %d TakenAt %v, want %v", e.ID, e.TakenAt, at)
			}
		}
		if at.Location() != time.UTC || at.Nanosecond() != 0 {
			t.Errorf("TakenAt %v not UTC whole seconds", at)
		}
		// It is a reading taken after the wait: later than the start of
		// the take by at least the time slept.
		match := -1
		for i, r := range readings {
			if r.UTC().Truncate(time.Second).Equal(at) {
				match = i
			}
		}
		if match < 0 {
			t.Fatalf("TakenAt %v is no Now reading %v", at, readings)
		}
		if readings[match].Sub(readings[0]) < 3*time.Second {
			t.Errorf("TakenAt %v was read before the wait ended", at)
		}
	})

	t.Run("fn once per event in id order", func(t *testing.T) {
		// R-ZP28-TKEU
		q, _ := routedQueue(t)
		if got := take(t, q, "alpha"); !reflect.DeepEqual(ids(got), []int64{1, 4, 7}) {
			t.Errorf("fn saw %v, want [1 4 7]", ids(got))
		}
	})

	t.Run("events equal what Add recorded", func(t *testing.T) {
		// R-ZQA5-7C5J
		q, _ := newQueue(t)
		if err := q.SetDefault("a"); err != nil {
			t.Fatal(err)
		}
		var want []queue.Event
		for _, b := range []string{`{"x":"<&>"}`, `"é"`, `[1, 2]`} {
			want = append(want, add(t, q, "t", "src "+b, "", b).Event)
		}
		got := take(t, q, "a")
		if len(got) != len(want) {
			t.Fatalf("took %d, want %d", len(got), len(want))
		}
		for i := range got {
			if !sameEvent(got[i], want[i]) {
				t.Errorf("took %+v, Add recorded %+v", got[i], want[i])
			}
		}
	})

	t.Run("fn runs after commit", func(t *testing.T) {
		// R-ZRI1-L3W8
		q, path := routedQueue(t)
		other := open(t, path, noSleep(t))
		err := q.Take("alpha", func(queue.Event) error {
			for _, e := range list(t, other) {
				if e.Type == "t1" && (!e.Taken || e.TakenBy != "alpha") {
					t.Errorf("event %d not yet taken while fn runs", e.ID)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("no transaction while fn runs", func(t *testing.T) {
		// R-ZSPX-YVMX
		q, path := routedQueue(t)
		slept := false
		other := open(t, path, queue.Options{
			Now:   func() time.Time { return base },
			Sleep: func(time.Duration) { slept = true },
		})
		err := q.Take("alpha", func(queue.Event) error {
			_, err := other.Add("t9", "s", "", "{}")
			return err
		})
		if err != nil {
			t.Fatalf("Add inside fn: %v", err)
		}
		if slept {
			t.Error("Add inside fn waited for the take")
		}
	})

	t.Run("fn error", func(t *testing.T) {
		// R-6USC-BZYN
		q, _ := routedQueue(t)
		boom := errors.New("cannot write")
		calls := 0
		err := q.Take("alpha", func(queue.Event) error {
			calls++
			if calls == 2 {
				return boom
			}
			return nil
		})
		if !errors.Is(err, boom) {
			t.Errorf("Take = %v, want fn's error", err)
		}
		if calls != 2 {
			t.Errorf("fn called %d times after failing, want 2", calls)
		}
		for _, e := range list(t, q) {
			if e.Type == "t1" && (!e.Taken || e.TakenBy != "alpha") {
				t.Errorf("event %d not taken", e.ID)
			}
		}
		if got := take(t, q, "alpha"); len(got) != 0 {
			t.Errorf("a later Take handed out %v", ids(got))
		}
	})

	t.Run("nothing waiting", func(t *testing.T) {
		// R-6X85-3JG1
		q, _ := routedQueue(t)
		take(t, q, "alpha")
		before := list(t, q)
		for _, agent := range []string{"alpha", "nobody"} {
			called := false
			if err := q.Take(agent, func(queue.Event) error { called = true; return nil }); err != nil {
				t.Errorf("Take(%q) = %v", agent, err)
			}
			if called {
				t.Errorf("Take(%q) called fn", agent)
			}
		}
		sameEntries(t, list(t, q), before)
	})

	t.Run("never handed out twice", func(t *testing.T) {
		// R-6YG1-HB6Q
		q, _ := newQueue(t) // Now is fixed: both takes share one instant
		if err := q.SetDefault("a"); err != nil {
			t.Fatal(err)
		}
		add(t, q, "t", "s", "", "{}")
		add(t, q, "t", "s", "", "{}")
		first := take(t, q, "a")
		taken := list(t, q)
		add(t, q, "t", "s", "", "{}")
		second := take(t, q, "a")
		if !reflect.DeepEqual(ids(first), []int64{1, 2}) || !reflect.DeepEqual(ids(second), []int64{3}) {
			t.Errorf("first %v, second %v; want [1 2], [3]", ids(first), ids(second))
		}
		after := list(t, q)
		sameEntries(t, after[:2], taken)
	})

	t.Run("nothing is removed or returned to waiting", func(t *testing.T) {
		// R-6ZNX-V2XF
		q, _ := routedQueue(t)
		check := func(prev []queue.Entry) []queue.Entry {
			t.Helper()
			now := list(t, q)
			if len(now) < len(prev) {
				t.Fatalf("events went from %d to %d", len(prev), len(now))
			}
			for i, p := range prev {
				if !sameEvent(now[i].Event, p.Event) || (p.Taken && (!now[i].Taken || now[i].TakenBy != p.TakenBy || !now[i].TakenAt.Equal(p.TakenAt))) {
					t.Errorf("event %d changed from %+v to %+v", p.ID, p, now[i])
				}
			}
			return now
		}
		prev := list(t, q)
		steps := []func() error{
			func() error { _, err := q.Add("t1", "s", "k", "{}"); return err },
			func() error { _, err := q.Add("t1", "s", "k", "{}"); return err },
			func() error { return q.Take("alpha", func(queue.Event) error { return nil }) },
			func() error { return q.SetRoute("t1", "bravo") },
			func() error { return q.Take("bravo", func(queue.Event) error { return nil }) },
			func() error { return q.RemoveRoute("t2") },
			func() error { return q.SetDefault("delta") },
			func() error { return q.Take("delta", func(queue.Event) error { return errors.New("x") }) },
			func() error { return q.List(func(queue.Entry) error { return nil }) },
			func() error { _, err := q.Routes(); return err },
		}
		for _, s := range steps {
			_ = s()
			prev = check(prev)
		}
	})
}
