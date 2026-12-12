package cli_test

import (
	"testing"

	"github.com/mgreenly/event/internal/queue"
)

// R-X4T6-JU5C: routes prints the default first, then each route sorted by
// type; nothing when there are none.
func TestRoutesOutput(t *testing.T) {
	e := newEnv(t)
	if r := e.run("routes"); r.stdout != "" || r.stderr != "" || r.code != 0 {
		t.Errorf("no routes: Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	e.with(func(q *queue.Queue) error {
		for _, rt := range []queue.Route{{Type: "zeta.t", Agent: "delta"}, {Type: "file.arrived", Agent: "charlie"}, {Type: "beta.t", Agent: "bravo"}} {
			if err := q.SetRoute(rt.Type, rt.Agent); err != nil {
				return err
			}
		}
		return nil
	})
	if r := e.run("routes"); r.stdout != "beta.t bravo\nfile.arrived charlie\nzeta.t delta\n" || r.stderr != "" || r.code != 0 {
		t.Errorf("no default: Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	e.mustRun("route", "default", "alpha")
	if r := e.run("routes"); r.stdout != "default alpha\nbeta.t bravo\nfile.arrived charlie\nzeta.t delta\n" || r.stderr != "" || r.code != 0 {
		t.Errorf("with default: Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	e2 := newEnv(t)
	e2.mustRun("route", "default", "alpha")
	if r := e2.run("routes"); r.stdout != "default alpha\n" {
		t.Errorf("only a default: stdout %q", r.stdout)
	}
}

// R-X612-XLW1: route set makes the type route to the agent, replacing its
// route, silently.
func TestRouteSet(t *testing.T) {
	e := newEnv(t)
	for _, agent := range []string{"alpha", "bravo"} {
		r := e.run("route", "set", "file.arrived", agent)
		if r.stdout != "" || r.stderr != "" || r.code != 0 {
			t.Errorf("Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
		}
		got := e.routeTable()
		if len(got.ByType) != 1 || got.ByType[0] != (queue.Route{Type: "file.arrived", Agent: agent}) {
			t.Errorf("routes %+v, want file.arrived to %s", got, agent)
		}
	}
}

// R-X78Z-BDMQ: route remove removes the route and leaves the default.
func TestRouteRemove(t *testing.T) {
	e := newEnv(t)
	e.mustRun("route", "set", "file.arrived", "alpha")
	e.mustRun("route", "default", "bravo")
	r := e.run("route", "remove", "file.arrived")
	if r.stdout != "" || r.stderr != "" || r.code != 0 {
		t.Errorf("Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if got := e.routeTable(); len(got.ByType) != 0 || got.Default != "bravo" {
		t.Errorf("routes %+v, want only the default bravo", got)
	}
}

// R-X8GV-P5DF: route remove of a type with no route reports it and changes
// nothing.
func TestRouteRemoveMissingRoute(t *testing.T) {
	e := newEnv(t)
	e.mustRun("route", "default", "bravo")
	e.with(func(q *queue.Queue) error { return q.SetRoute("other.thing", "charlie") })
	before := e.snapshot()
	r := e.run("route", "remove", "file.arrived")
	if r.stderr != "event: no route for 'file.arrived'\n" || r.stdout != "" || r.code != 1 {
		t.Errorf("Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if after := e.snapshot(); after != before {
		t.Errorf("queue changed:\nbefore %s\nafter  %s", before, after)
	}
}

// R-X9OS-2X44: route default makes the agent the default, replacing any,
// silently.
func TestRouteDefault(t *testing.T) {
	e := newEnv(t)
	for _, agent := range []string{"alpha", "bravo"} {
		r := e.run("route", "default", agent)
		if r.stdout != "" || r.stderr != "" || r.code != 0 {
			t.Errorf("Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
		}
		if got := e.routeTable(); got.Default != agent {
			t.Errorf("default %q, want %q", got.Default, agent)
		}
	}
}
