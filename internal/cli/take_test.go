package cli_test

import (
	"strings"
	"testing"

	"github.com/mgreenly/event/internal/queue"
)

// prepTake fills a queue with three events for alpha and one for bravo,
// interleaved.
func prepTake(e *env) {
	e.t.Helper()
	e.with(func(q *queue.Queue) error {
		if err := q.SetRoute("file.arrived", "alpha"); err != nil {
			return err
		}
		if err := q.SetRoute("other.thing", "bravo"); err != nil {
			return err
		}
		for _, a := range []struct{ typ, body string }{
			{"file.arrived", `{"path":"/a/1"}`},
			{"other.thing", `{"n":1}`},
			{"file.arrived", `{"path":"/a/2"}`},
			{"file.arrived", `{"path":"/a/3","label":"x"}`},
		} {
			if _, err := q.Add(a.typ, "scanner", "", a.body); err != nil {
				return err
			}
		}
		return nil
	})
}

// takenBy returns the envelopes of the events agent has taken, in id order.
func takenBy(e *env, agent string) string {
	var b strings.Builder
	for _, en := range e.entries() {
		if en.Taken && en.TakenBy == agent {
			b.WriteString(envelope(e.t, en.Event))
		}
	}
	return b.String()
}

// R-GUGR-9EUM: take prints each event handed to the agent in id order;
// with none waiting it prints nothing.
func TestTakePrintsEvents(t *testing.T) {
	e := newEnv(t)
	prepTake(e)
	r := e.run("take", "alpha")
	want := takenBy(e, "alpha")
	if strings.Count(want, "\n") != 3 {
		t.Fatalf("alpha took %q, want three events", want)
	}
	if r.stdout != want || r.stderr != "" || r.code != 0 {
		t.Errorf("Run = %d, stdout %q, stderr %q; want stdout %q", r.code, r.stdout, r.stderr, want)
	}
	for _, agent := range []string{"alpha", "charlie"} {
		if r := e.run("take", agent); r.stdout != "" || r.stderr != "" || r.code != 0 {
			t.Errorf("take %s with nothing waiting = %d, stdout %q, stderr %q", agent, r.code, r.stdout, r.stderr)
		}
	}
}

// R-WYPO-MZFV: take calls neither the starter nor the runner.
func TestTakeStartsNothing(t *testing.T) {
	e := newEnv(t)
	prepTake(e)
	e.mustRun("take", "alpha")
	e.mustRun("take", "charlie")
	e.checkUntouched()
}

// R-GVON-N6LB: a failed write of a taken event is reported as such.
func TestTakeWriteFailure(t *testing.T) {
	for _, ok := range []int{0, 1} {
		e := newEnv(t)
		prepTake(e)
		stderr, code := e.runTo(&failWriter{ok: ok}, "take", "alpha")
		if stderr != "event: cannot write the taken events\n" || code != 1 {
			t.Errorf("after %d writes: Run = %d, stderr %q", ok, code, stderr)
		}
	}
}

// R-X2DD-SANY: events a failed take marked stay taken by the agent.
func TestTakeWriteFailureKeepsTaken(t *testing.T) {
	e := newEnv(t)
	prepTake(e)
	e.runTo(&failWriter{ok: 1}, "take", "alpha")
	n := 0
	for _, en := range e.entries() {
		if en.Type == "file.arrived" {
			n++
			if !en.Taken || en.TakenBy != "alpha" {
				t.Errorf("event %d: taken %v by %q", en.ID, en.Taken, en.TakenBy)
			}
		}
	}
	if n != 3 {
		t.Fatalf("%d alpha events, want 3", n)
	}
	if r := e.run("take", "alpha"); r.stdout != "" || r.code != 0 {
		t.Errorf("later take = %d, stdout %q", r.code, r.stdout)
	}
	if r := e.run("list"); strings.Count(r.stdout, `"state":"taken","taken_by":"alpha"`) != 3 {
		t.Errorf("list shows %q", r.stdout)
	}
}

// R-GWWK-0YC0: list prints every entry's JSON in id order and changes
// nothing.
func TestListPrintsEntries(t *testing.T) {
	e := newEnv(t)
	if r := e.run("list"); r.stdout != "" || r.stderr != "" || r.code != 0 {
		t.Errorf("empty list = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	prepTake(e)
	e.mustRun("take", "bravo")
	before := e.snapshot()
	var want strings.Builder
	for _, en := range e.entries() {
		j, err := en.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		want.Write(j)
		want.WriteByte('\n')
	}
	r := e.run("list")
	if r.stdout != want.String() || r.stderr != "" || r.code != 0 {
		t.Errorf("Run = %d, stdout %q, stderr %q; want %q", r.code, r.stdout, r.stderr, want.String())
	}
	if after := e.snapshot(); after != before {
		t.Errorf("list changed the queue:\nbefore %s\nafter  %s", before, after)
	}
}

// R-7WQB-BAPK: after a failed write, take and list write no more.
func TestNoWriteAfterFailure(t *testing.T) {
	for _, cmd := range [][]string{{"take", "alpha"}, {"list"}} {
		e := newEnv(t)
		prepTake(e)
		w := &failWriter{ok: 1}
		e.runTo(w, cmd...)
		if w.tries != 2 {
			t.Errorf("%q attempted %d writes, want 2", cmd, w.tries)
		}
	}
}
