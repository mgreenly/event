package cli_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mgreenly/event/internal/queue"
	"github.com/mgreenly/event/internal/types"
)

// R-GT8U-VN3X: an owned add prints the recorded event's envelope and a
// newline, nothing on stderr, exit 0.
func TestAddPrintsEnvelope(t *testing.T) {
	e := newEnv(t)
	e.mustRun("route", "set", "file.arrived", "alpha")
	r := e.run("add", "file.arrived", "scanner", pathBody)
	got := e.entries()
	if len(got) != 1 {
		t.Fatalf("%d events recorded, want 1", len(got))
	}
	if want := envelope(t, got[0].Event); r.stdout != want || r.stderr != "" || r.code != 0 {
		t.Errorf("Run = %d, stdout %q, stderr %q; want stdout %q", r.code, r.stdout, r.stderr, want)
	}
}

// R-WOYH-KTIB: add records the body Validate returns: compacted, in the
// writer's field order.
func TestAddRecordsValidatedBody(t *testing.T) {
	typ, _ := types.Lookup("file.arrived")
	for _, body := range []string{
		"{ \"label\" : \"front desk\",\n  \"path\" : \"/data/inbox/scan-0001.pdf\" }",
		`{"path": "/data/inbox/scan-0002.pdf", "label": "x"}`,
	} {
		want, err := typ.Validate(body)
		if err != nil {
			t.Fatal(err)
		}
		e := newEnv(t)
		e.mustRun("route", "default", "alpha")
		e.mustRun("add", "file.arrived", "scanner", body)
		got := e.entries()
		if len(got) != 1 || got[0].Body != want {
			t.Errorf("recorded %+v, want body %q", got, want)
		}
	}
}

// R-7QMT-EG03: a repeated key, waiting or taken, writes nothing, records
// nothing and exits 0.
func TestAddRepeatedKey(t *testing.T) {
	for _, taken := range []bool{false, true} {
		e := newEnv(t)
		e.mustRun("route", "set", "file.arrived", "alpha")
		e.mustRun("add", "--key", "scan-0001", "file.arrived", "scanner", pathBody)
		if taken {
			e.mustRun("take", "alpha")
		}
		before := e.snapshot()
		r := e.run("add", "--key", "scan-0001", "file.arrived", "downloads", `{"path":"/data/inbox/other.pdf","label":"x"}`)
		if r.stdout != "" || r.stderr != "" || r.code != 0 {
			t.Errorf("taken %v: Run = %d, stdout %q, stderr %q", taken, r.code, r.stdout, r.stderr)
		}
		if after := e.snapshot(); after != before {
			t.Errorf("taken %v: queue changed:\nbefore %s\nafter  %s", taken, before, after)
		}
	}
}

// R-2KUE-H3FH: an add no route owns prints its envelope and warns on
// stderr, exit 0.
func TestAddUnrouted(t *testing.T) {
	e := newEnv(t)
	r := e.run("add", "file.arrived", "scanner", pathBody)
	got := e.entries()
	if len(got) != 1 {
		t.Fatalf("%d events, want 1", len(got))
	}
	wantErr := "event: no route for 'file.arrived' and no default route; the event waits until one is set\n"
	if r.stdout != envelope(t, got[0].Event) || r.stderr != wantErr || r.code != 0 {
		t.Errorf("Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

// R-7RUP-S7QS: an owned add starts one wake-up for the owning agent, the
// route's else the default's, after the event is in the queue.
func TestAddStartsWake(t *testing.T) {
	cases := []struct {
		name  string
		setup [][]string
		want  string
	}{
		{"route", [][]string{{"route", "set", "file.arrived", "alpha"}, {"route", "default", "bravo"}}, "alpha"},
		{"default", [][]string{{"route", "default", "bravo"}}, "bravo"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			for _, s := range c.setup {
				e.mustRun(s...)
			}
			var atStart int
			e.starter.onStart = func(string) { atStart = len(e.entries()) }
			e.mustRun("add", "file.arrived", "scanner", pathBody)
			if got := e.starter.calls(); !slices.Equal(got, []string{c.want}) {
				t.Errorf("Start calls %q, want [%q]", got, c.want)
			}
			if atStart != 1 {
				t.Errorf("the queue held %d events when Start was called, want 1", atStart)
			}
		})
	}
}

// R-7T2M-5ZHH: add starts no wake-up on exit 2, a used key, no owner, a
// busy queue, a queue that cannot open, or no state directory.
func TestAddStartsNoWake(t *testing.T) {
	cases := []struct {
		name string
		prep func(e *env)
		args []string
	}{
		{"usage", func(e *env) { e.mustRun("route", "set", "file.arrived", "alpha") },
			[]string{"add", "file.arrived", "scanner", "not json"}},
		{"used key", func(e *env) {
			e.with(func(q *queue.Queue) error {
				if err := q.SetRoute("file.arrived", "alpha"); err != nil {
					return err
				}
				_, err := q.Add("file.arrived", "scanner", "k1", pathBody)
				return err
			})
		}, []string{"add", "--key", "k1", "file.arrived", "scanner", pathBody}},
		{"no owner", func(*env) {}, []string{"add", "file.arrived", "scanner", pathBody}},
		{"busy", func(e *env) {
			e.with(func(q *queue.Queue) error { return q.SetRoute("file.arrived", "alpha") })
			e.hold()
		}, []string{"add", "file.arrived", "scanner", pathBody}},
		{"cannot open", func(e *env) {
			blocker := filepath.Join(e.root, "blocker")
			if err := os.WriteFile(blocker, nil, 0o600); err != nil {
				e.t.Fatal(err)
			}
			e.vars["XDG_STATE_HOME"] = blocker
		}, []string{"add", "file.arrived", "scanner", pathBody}},
		{"no state directory", func(e *env) { e.vars = map[string]string{} },
			[]string{"add", "file.arrived", "scanner", pathBody}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			c.prep(e)
			e.starter.agents = nil
			e.run(c.args...)
			if got := e.starter.calls(); len(got) != 0 {
				t.Errorf("Start called with %q", got)
			}
		})
	}
}

// R-WTU3-3WH3: add's output and exit code do not depend on Start's
// result.
func TestAddIgnoresStartError(t *testing.T) {
	e := newEnv(t)
	e.mustRun("route", "set", "file.arrived", "alpha")
	e.starter.err = errors.New("cannot start")
	r := e.run("add", "file.arrived", "scanner", pathBody)
	got := e.entries()
	if len(got) != 1 {
		t.Fatalf("%d events, want 1", len(got))
	}
	if r.stdout != envelope(t, got[0].Event) || r.stderr != "" || r.code != 0 {
		t.Errorf("Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

// R-WV1Z-HO7S: add never calls the runner.
func TestAddCallsNoRunner(t *testing.T) {
	e := newEnv(t)
	e.mustRun("route", "set", "file.arrived", "alpha")
	e.mustRun("add", "file.arrived", "scanner", pathBody)
	e.run("add", "file.arrived", "scanner", "not json")
	if got := e.runner.calls(); len(got) != 0 {
		t.Errorf("Runner called: %+v", got)
	}
}

// R-WW9V-VFYH: when writing the envelope fails the event stays recorded and
// the wake-up is still started.
func TestAddWriteFailureKeepsEvent(t *testing.T) {
	e := newEnv(t)
	e.mustRun("route", "set", "file.arrived", "alpha")
	e.runTo(&failWriter{}, "add", "file.arrived", "scanner", pathBody)
	if got := e.entries(); len(got) != 1 || got[0].Taken {
		t.Errorf("events %+v, want one waiting", got)
	}
	if got := e.starter.calls(); !slices.Equal(got, []string{"alpha"}) {
		t.Errorf("Start calls %q, want [alpha]", got)
	}
}
