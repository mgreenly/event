package queue_test

import (
	"errors"
	"testing"
	"time"

	"github.com/mgreenly/event/internal/queue"
)

func TestAdd(t *testing.T) {
	t.Run("records a new waiting event", func(t *testing.T) {
		// R-6CHU-LFU8
		q, _ := newQueue(t)
		add(t, q, "t", "s0", "k", `{"first":true}`)
		cases := []struct{ typ, source, key, body string }{
			{"t", "s1", "", `{"a":1}`},
			{"t", "s2", "other", `{"b":2}`},
			{"u", "s3", "k", `[3]`},
		}
		for _, c := range cases {
			r := add(t, q, c.typ, c.source, c.key, c.body)
			if !r.New {
				t.Errorf("Add(%+v): New false", c)
			}
			es := list(t, q)
			last := es[len(es)-1]
			if last.Taken || last.Type != c.typ || last.Source != c.source || last.Body != c.body {
				t.Errorf("List shows %+v for %+v", last, c)
			}
			if !sameEvent(r.Event, last.Event) {
				t.Errorf("AddResult event %+v, List %+v", r.Event, last.Event)
			}
		}
	})

	t.Run("ids", func(t *testing.T) {
		// R-6DPQ-Z7KX
		path := dbPath(t)
		c := newClock(base)
		q := open(t, path, c.options())
		if r := add(t, q, "t", "s", "k", "{}"); r.Event.ID != 1 {
			t.Errorf("first id %d, want 1", r.Event.ID)
		}
		if r := add(t, q, "t", "s", "", "{}"); r.Event.ID != 2 {
			t.Errorf("second id %d, want 2", r.Event.ID)
		}
		if r := add(t, q, "t", "s", "k", "{}"); r.New {
			t.Fatal("repeated key recorded")
		}
		h := hold(t, path)
		if _, err := q.Add("t", "s", "", "{}"); !errors.Is(err, queue.ErrBusy) {
			t.Fatalf("Add = %v, want ErrBusy", err)
		}
		h.release()
		if r := add(t, q, "t", "s", "", "{}"); r.Event.ID != 3 {
			t.Errorf("id after a repeat and an error %d, want 3", r.Event.ID)
		}
		got := []int64{}
		for _, e := range list(t, q) {
			got = append(got, e.ID)
		}
		if len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
			t.Errorf("ids %v, want [1 2 3]", got)
		}
	})

	t.Run("time", func(t *testing.T) {
		// R-6EXN-CZBM
		zone := time.FixedZone("plus", 5*3600+1800)
		start := time.Date(2024, 5, 6, 7, 8, 9, 999_999_999, zone)
		c := newClock(start)
		path := dbPath(t)
		q := open(t, path, c.options())
		r := add(t, q, "t", "s", "", "{}")
		want := start.UTC().Truncate(time.Second)
		if !r.Event.Time.Equal(want) || r.Event.Time.Location() != time.UTC {
			t.Errorf("Time %v (%v), want %v UTC", r.Event.Time, r.Event.Time.Location(), want)
		}

		// After a busy wait the time is read once the wait is over.
		h := hold(t, path)
		c.afterSleep = func(elapsed time.Duration) {
			if elapsed >= 5*time.Second {
				h.release()
			}
		}
		r = add(t, q, "t", "s", "", "{}")
		want = c.current().UTC().Truncate(time.Second)
		if !r.Event.Time.Equal(want) || r.Event.Time.Location() != time.UTC {
			t.Errorf("Time after a wait %v, want %v", r.Event.Time, want)
		}
		es := list(t, q)
		if !es[1].Time.Equal(want) {
			t.Errorf("List Time %v, want %v", es[1].Time, want)
		}
	})

	t.Run("exact bytes", func(t *testing.T) {
		// R-6G5J-QR2B
		q, _ := newQueue(t)
		pairs := []struct{ source, body string }{
			{"héllo wörld ✓", `{"text":"日本語 ✓ é"}`},
			{"a<b>&c", `{"html":"<b>&amp;</b>","raw":"<>&"}`},
			{`back\slash "quoted"`, `{"esc":"<\\n\"\té"}`},
		}
		for _, p := range pairs {
			add(t, q, "t", p.source, "", p.body)
		}
		for i, e := range list(t, q) {
			if e.Source != pairs[i].source || e.Body != pairs[i].body {
				t.Errorf("event %d: source %q body %q, want %q %q", i, e.Source, e.Body, pairs[i].source, pairs[i].body)
			}
		}
	})

	t.Run("repeated key", func(t *testing.T) {
		// R-6HDG-4IT0
		q, _ := newQueue(t)
		if err := q.SetDefault("a"); err != nil {
			t.Fatal(err)
		}
		add(t, q, "t", "s", "k1", `{"v":1}`)
		add(t, q, "t", "s", "k2", `{"v":2}`)
		take(t, q, "a")
		add(t, q, "t", "s", "k3", `{"v":3}`)
		before := list(t, q)
		for _, k := range []string{"k1", "k3"} {
			r, err := q.Add("t", "other source", k, `{"different":true}`)
			if err != nil || r.New || r.Agent != "" || r.Event != (queue.Event{}) {
				t.Errorf("repeat of %s: %+v, %v; want zero AddResult, nil", k, r, err)
			}
		}
		sameEntries(t, list(t, q), before)
	})

	t.Run("key belongs to its type", func(t *testing.T) {
		// R-6ILC-IAJP
		q, _ := newQueue(t)
		add(t, q, "t", "s", "k", "{}")
		if r := add(t, q, "u", "s", "k", "{}"); !r.New {
			t.Error("same key under another type was not recorded")
		}
		if n := len(list(t, q)); n != 2 {
			t.Errorf("%d events, want 2", n)
		}
	})

	t.Run("empty key never repeats", func(t *testing.T) {
		// R-6JT8-W2AE
		q, _ := newQueue(t)
		add(t, q, "t", "s", "", "{}")
		r1 := add(t, q, "t", "s", "", "{}")
		add(t, q, "t", "s", "k", "{}")
		r2 := add(t, q, "t", "s", "", "{}")
		if !r1.New || !r2.New {
			t.Error("a keyless add was treated as a repeat")
		}
		if n := len(list(t, q)); n != 4 {
			t.Errorf("%d events, want 4", n)
		}
	})

	t.Run("keys are exact bytes", func(t *testing.T) {
		// R-6L15-9U13
		q, _ := newQueue(t)
		for _, k := range []string{"key", "KEY", "Key", "key ", "key  "} {
			if r := add(t, q, "t", "s", k, "{}"); !r.New {
				t.Errorf("key %q treated as a repeat", k)
			}
		}
	})

	t.Run("reports the agent", func(t *testing.T) {
		// R-6M91-NLRS
		q, _ := newQueue(t)
		if r := add(t, q, "t", "s", "", "{}"); r.Agent != "" {
			t.Errorf("no route, no default: Agent %q", r.Agent)
		}
		if err := q.SetDefault("dflt"); err != nil {
			t.Fatal(err)
		}
		if r := add(t, q, "t", "s", "", "{}"); r.Agent != "dflt" {
			t.Errorf("default only: Agent %q", r.Agent)
		}
		if err := q.SetRoute("t", "alpha"); err != nil {
			t.Fatal(err)
		}
		if r := add(t, q, "t", "s", "", "{}"); r.Agent != "alpha" {
			t.Errorf("routed: Agent %q", r.Agent)
		}
		if r := add(t, q, "u", "s", "", "{}"); r.Agent != "dflt" {
			t.Errorf("other type: Agent %q", r.Agent)
		}
	})

	t.Run("does not bind the agent", func(t *testing.T) {
		// R-6NGY-1DIH
		q, _ := newQueue(t)
		if err := q.SetRoute("t", "alpha"); err != nil {
			t.Fatal(err)
		}
		r := add(t, q, "t", "s", "", "{}")
		if r.Agent != "alpha" {
			t.Fatalf("Agent %q", r.Agent)
		}
		if err := q.SetRoute("t", "bravo"); err != nil {
			t.Fatal(err)
		}
		if got := take(t, q, "alpha"); len(got) != 0 {
			t.Errorf("the reported agent took %v", ids(got))
		}
		if got := take(t, q, "bravo"); len(got) != 1 || got[0].ID != r.Event.ID {
			t.Errorf("the routed agent took %v", ids(got))
		}
	})
}
