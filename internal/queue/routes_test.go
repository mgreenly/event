package queue_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/mgreenly/event/internal/queue"
)

func TestRoutes(t *testing.T) {
	t.Run("SetRoute", func(t *testing.T) {
		// R-75RF-RXMW
		q, _ := newQueue(t)
		for _, r := range [][2]string{{"a", "x"}, {"b", "y"}, {"c", "z"}} {
			if err := q.SetRoute(r[0], r[1]); err != nil {
				t.Fatal(err)
			}
		}
		if err := q.SetDefault("d"); err != nil {
			t.Fatal(err)
		}
		if err := q.SetRoute("b", "w"); err != nil {
			t.Fatal(err)
		}
		want := queue.Routes{Default: "d", ByType: []queue.Route{{"a", "x"}, {"b", "w"}, {"c", "z"}}}
		sameRoutes(t, routes(t, q), want)
	})

	t.Run("RemoveRoute", func(t *testing.T) {
		// R-76ZC-5PDL
		q, _ := newQueue(t)
		for _, r := range [][2]string{{"a", "x"}, {"b", "y"}, {"c", "z"}} {
			if err := q.SetRoute(r[0], r[1]); err != nil {
				t.Fatal(err)
			}
		}
		if err := q.SetDefault("d"); err != nil {
			t.Fatal(err)
		}
		if err := q.RemoveRoute("b"); err != nil {
			t.Fatal(err)
		}
		want := queue.Routes{Default: "d", ByType: []queue.Route{{"a", "x"}, {"c", "z"}}}
		sameRoutes(t, routes(t, q), want)
		for _, typ := range []string{"b", "nope", "A"} {
			if err := q.RemoveRoute(typ); !errors.Is(err, queue.ErrNoRoute) {
				t.Errorf("RemoveRoute(%q) = %v, want ErrNoRoute", typ, err)
			}
		}
		sameRoutes(t, routes(t, q), want)
	})

	t.Run("SetDefault", func(t *testing.T) {
		// R-7878-JH4A
		q, _ := newQueue(t)
		if err := q.SetRoute("a", "x"); err != nil {
			t.Fatal(err)
		}
		for _, d := range []string{"first", "second"} {
			if err := q.SetDefault(d); err != nil {
				t.Fatal(err)
			}
			sameRoutes(t, routes(t, q), queue.Routes{Default: d, ByType: []queue.Route{{"a", "x"}}})
		}
	})

	t.Run("Routes", func(t *testing.T) {
		// R-79F4-X8UZ
		q, _ := newQueue(t)
		sameRoutes(t, routes(t, q), queue.Routes{})
		for _, typ := range []string{"b", "a", "B", "aa", "é", "A"} {
			if err := q.SetRoute(typ, "agent-"+typ); err != nil {
				t.Fatal(err)
			}
		}
		r := routes(t, q)
		var got []string
		for _, rt := range r.ByType {
			got = append(got, rt.Type)
			if rt.Agent != "agent-"+rt.Type {
				t.Errorf("route %+v", rt)
			}
		}
		if want := []string{"A", "B", "a", "aa", "b", "é"}; !reflect.DeepEqual(got, want) || r.Default != "" {
			t.Errorf("Routes = %+v, want types %v and no default", r, want)
		}
		if err := q.SetDefault("d"); err != nil {
			t.Fatal(err)
		}
		r1 := routes(t, q)
		r2 := routes(t, q)
		if r1.Default != "d" {
			t.Errorf("Default %q, want d", r1.Default)
		}
		sameRoutes(t, r2, r1)
	})

	t.Run("route changes leave events alone", func(t *testing.T) {
		// R-7AN1-B0LO
		q, _ := routedQueue(t)
		take(t, q, "alpha")
		before := list(t, q)
		for _, op := range []func() error{
			func() error { return q.SetRoute("t3", "delta") },
			func() error { return q.SetRoute("t1", "echo") },
			func() error { return q.RemoveRoute("t2") },
			func() error { return q.SetDefault("foxtrot") },
		} {
			if err := op(); err != nil {
				t.Fatal(err)
			}
			sameEntries(t, list(t, q), before)
		}
	})

	t.Run("no checks on names", func(t *testing.T) {
		// R-7BUX-OSCD
		q, _ := newQueue(t)
		typ, agent, source, key := "no such type!", "agent with spaces", "  odd source  ", "key / with: punctuation"
		if err := q.SetRoute(typ, agent); err != nil {
			t.Fatal(err)
		}
		if err := q.SetDefault("default agent ✓"); err != nil {
			t.Fatal(err)
		}
		r := add(t, q, typ, source, key, "{}")
		if r.Agent != agent {
			t.Errorf("Agent %q", r.Agent)
		}
		add(t, q, "Ünknown type", source, key, "{}")
		if got := take(t, q, agent); len(got) != 1 || got[0].Type != typ || got[0].Source != source {
			t.Errorf("Take(%q) = %+v", agent, got)
		}
		if got := take(t, q, "default agent ✓"); len(got) != 1 || got[0].Type != "Ünknown type" {
			t.Errorf("Take(default) = %+v", got)
		}
		rs := routes(t, q)
		if rs.Default != "default agent ✓" || len(rs.ByType) != 1 || rs.ByType[0] != (queue.Route{Type: typ, Agent: agent}) {
			t.Errorf("Routes = %+v", rs)
		}
	})

	t.Run("repointing a route", func(t *testing.T) {
		// R-7D2U-2K32
		q, _ := newQueue(t)
		if err := q.SetRoute("t", "alpha"); err != nil {
			t.Fatal(err)
		}
		add(t, q, "t", "s", "", "{}")
		take(t, q, "alpha")
		takenBefore := list(t, q)[0]
		add(t, q, "t", "s", "", "{}")
		add(t, q, "t", "s", "", "{}")
		if err := q.SetRoute("t", "bravo"); err != nil {
			t.Fatal(err)
		}
		if got := take(t, q, "alpha"); len(got) != 0 {
			t.Errorf("Take(alpha) = %v", ids(got))
		}
		if got := take(t, q, "bravo"); !reflect.DeepEqual(ids(got), []int64{2, 3}) {
			t.Errorf("Take(bravo) = %v, want [2 3]", ids(got))
		}
		sameEntries(t, list(t, q)[:1], []queue.Entry{takenBefore})
	})

	t.Run("changing the default", func(t *testing.T) {
		// R-7EAQ-GBTR
		q, _ := newQueue(t)
		if err := q.SetRoute("routed", "alpha"); err != nil {
			t.Fatal(err)
		}
		if err := q.SetDefault("bravo"); err != nil {
			t.Fatal(err)
		}
		add(t, q, "u1", "s", "", "{}")
		take(t, q, "bravo")
		takenBefore := list(t, q)[0]
		add(t, q, "u1", "s", "", "{}")
		add(t, q, "routed", "s", "", "{}")
		add(t, q, "u2", "s", "", "{}")
		if err := q.SetDefault("charlie"); err != nil {
			t.Fatal(err)
		}
		if got := take(t, q, "bravo"); len(got) != 0 {
			t.Errorf("Take(old default) = %v", ids(got))
		}
		if got := take(t, q, "charlie"); !reflect.DeepEqual(ids(got), []int64{2, 4}) {
			t.Errorf("Take(charlie) = %v, want [2 4]", ids(got))
		}
		sameEntries(t, list(t, q)[:1], []queue.Entry{takenBefore})
		if e := list(t, q)[2]; e.Taken {
			t.Errorf("routed event taken: %+v", e)
		}
	})

	t.Run("removing a route", func(t *testing.T) {
		// R-7FIM-U3KG
		q, _ := newQueue(t)
		if err := q.SetRoute("t", "alpha"); err != nil {
			t.Fatal(err)
		}
		if err := q.SetDefault("dflt"); err != nil {
			t.Fatal(err)
		}
		add(t, q, "t", "s", "", "{}")
		add(t, q, "t", "s", "", "{}")
		if err := q.RemoveRoute("t"); err != nil {
			t.Fatal(err)
		}
		if got := take(t, q, "dflt"); !reflect.DeepEqual(ids(got), []int64{1, 2}) {
			t.Errorf("Take(default) = %v, want [1 2]", ids(got))
		}
	})
}
