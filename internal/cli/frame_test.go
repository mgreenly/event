package cli_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mgreenly/event/internal/queue"
)

// queueLines are a valid command line of each queue command.
var queueLines = [][]string{
	{"add", "file.arrived", "scanner", pathBody},
	{"take", "alpha"},
	{"list"},
	{"routes"},
	{"route", "set", "file.arrived", "alpha"},
	{"route", "remove", "file.arrived"},
	{"route", "default", "alpha"},
}

// R-WHN3-A725: the queue commands use the queue queue.Path finds through
// d.Getenv, with d.Now as clock and d.Sleep as wait, never the process
// environment.
func TestQueueFrameUsesDeps(t *testing.T) {
	elsewhere := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(elsewhere, "xdg"))
	t.Setenv("HOME", filepath.Join(elsewhere, "home"))

	for _, args := range queueLines {
		e := newEnv(t)
		e.run(args...)
		if _, err := os.Stat(e.dbPath()); err != nil {
			t.Errorf("Run(%q): no database at queue.Path(d.Getenv): %v", args, err)
		}
	}
	if ents, err := os.ReadDir(elsewhere); err != nil || len(ents) != 0 {
		t.Errorf("the process environment's state was touched: %v %v", ents, err)
	}

	// d.Now is the clock the queue records by.
	e := newEnv(t)
	e.clock.t = time.Date(2031, 7, 8, 9, 10, 11, 0, time.UTC)
	e.mustRun("add", "file.arrived", "scanner", pathBody)
	if got := e.entries(); len(got) != 1 || !got[0].Time.Equal(e.clock.t) {
		t.Errorf("event time %v, want the injected clock's %v", got, e.clock.t)
	}

	// d.Sleep is how the queue waits.
	e = newEnv(t)
	e.hold()
	e.run("route", "default", "alpha")
	if n, d := e.clock.sleepTotal(); n == 0 || d < queue.BusyLimit {
		t.Errorf("waited through d.Sleep %d times for %v", n, d)
	}
}

// R-GQT2-43MJ: each queue command creates the queue with D2's directory and
// file modes.
func TestQueueCommandsCreateQueue(t *testing.T) {
	for _, args := range queueLines {
		e := newEnv(t)
		e.run(args...)
		db := e.dbPath()
		fi, err := os.Stat(db)
		if err != nil {
			t.Errorf("Run(%q): %v", args, err)
			continue
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("Run(%q): database mode %v", args, fi.Mode().Perm())
		}
		for _, dir := range []string{filepath.Dir(db), e.stateDir()} {
			di, err := os.Stat(dir)
			if err != nil || di.Mode().Perm() != 0o700 {
				t.Errorf("Run(%q): directory %s: %v %v", args, dir, di, err)
			}
		}
	}
}

// R-WIUZ-NYSU: help, --version, types, type and __wake work with an empty
// environment and create no state.
func TestNoQueueCommands(t *testing.T) {
	lines := [][]string{
		{"help"},
		{"--version"},
		{"types"},
		{"type", "file.arrived"},
		{"__wake", "alpha"},
	}
	for _, args := range lines {
		e := newEnv(t)
		e.vars = map[string]string{}
		if r := e.run(args...); r.code != 0 || r.stderr != "" {
			t.Errorf("empty environment: Run(%q) = %d, stderr %q", args, r.code, r.stderr)
		}
		e = newEnv(t)
		if r := e.run(args...); r.code != 0 {
			t.Errorf("Run(%q) = %d", args, r.code)
		}
		if e.stateExists() {
			t.Errorf("Run(%q) created the state directory", args)
		}
	}
}

// R-WK2W-1QJJ: with no state directory, a queue command reports it and
// creates nothing.
func TestNoStateDirectory(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	for _, args := range queueLines {
		e := newEnv(t)
		e.vars = map[string]string{"XDG_STATE_HOME": "relative/state"}
		r := e.run(args...)
		if r.stderr != "event: no state directory: set XDG_STATE_HOME or HOME\n" || r.stdout != "" || r.code != 1 {
			t.Errorf("Run(%q) = %d, stdout %q, stderr %q", args, r.code, r.stdout, r.stderr)
		}
		e.checkUntouched()
	}
	if ents, err := os.ReadDir(cwd); err != nil || len(ents) != 0 {
		t.Errorf("something was created: %v %v", ents, err)
	}
}

// R-WLAS-FIA8: a queue that cannot be opened is reported with its path and
// the cause quoted line by line.
// R-NQWL-WB1S: the path in the first line is escaped; the quoted cause is
// written as given.
func TestCannotOpenQueue(t *testing.T) {
	e := newEnv(t)
	blocker := filepath.Join(e.root, "st\nate")
	if err := os.WriteFile(blocker, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.vars["XDG_STATE_HOME"] = blocker
	path := e.dbPath()

	_, err := queue.Open(path, queue.Options{Now: e.clock.Now, Sleep: e.clock.Sleep})
	var oe *queue.OpenError
	if !errors.As(err, &oe) {
		t.Fatalf("queue.Open = %v, want an OpenError", err)
	}
	var want strings.Builder
	want.WriteString("event: cannot open the queue at " + strings.ReplaceAll(oe.Path, "\n", `\x0a`) + "\n\n")
	for _, l := range strings.Split(oe.Err.Error(), "\n") {
		want.WriteString("> " + l + "\n")
	}

	for _, args := range queueLines {
		r := e.run(args...)
		if r.stderr != want.String() || r.stdout != "" || r.code != 1 {
			t.Errorf("Run(%q) = %d, stdout %q, stderr %q; want %q", args, r.code, r.stdout, r.stderr, want.String())
		}
	}
	e.checkUntouched()
}

// R-GS0Y-HVD8: a writing command that finds the queue held busy until
// BusyLimit gives up, changing nothing and starting nothing.
func TestBusyQueue(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"add", []string{"add", "file.arrived", "scanner", pathBody}},
		{"take", []string{"take", "alpha"}},
		{"route set", []string{"route", "set", "file.arrived", "bravo"}},
		{"route remove", []string{"route", "remove", "file.arrived"}},
		{"route default", []string{"route", "default", "bravo"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.with(func(q *queue.Queue) error {
				if err := q.SetRoute("file.arrived", "alpha"); err != nil {
					return err
				}
				_, err := q.Add("file.arrived", "scanner", "", pathBody)
				return err
			})
			before := e.snapshot()
			release := e.hold()
			start := e.clock.Now()
			r := e.run(c.args...)
			release()
			if r.stderr != "event: the queue stayed busy for 10s\n" || r.stdout != "" || r.code != 1 {
				t.Errorf("Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
			}
			if n, d := e.clock.sleepTotal(); n == 0 || e.clock.Now().Sub(start) < queue.BusyLimit || d != e.clock.Now().Sub(start) {
				t.Errorf("waited %d times for %v through d.Sleep", n, d)
			}
			if after := e.snapshot(); after != before {
				t.Errorf("queue changed:\nbefore %s\nafter  %s", before, after)
			}
			e.checkUntouched()
		})
	}
}
