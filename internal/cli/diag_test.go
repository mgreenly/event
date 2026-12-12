package cli_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mgreenly/event/internal/types"
)

const nameDetail = "a name is one or more letters, digits, '.', '_' or '-'"

// R-VLXP-C5S3: a usage diagnostic is its line, an empty line and the help
// pointer on stderr, nothing on stdout, exit 2.
func TestUsageDiagnosticShape(t *testing.T) {
	e := newEnv(t)
	r := e.run("bogus")
	want := "event: unknown command 'bogus'\n\nsee 'event help' for usage\n"
	if r.stderr != want || r.stdout != "" || r.code != 2 {
		t.Errorf("Run(bogus) = %d, stdout %q, stderr %q; want stderr %q", r.code, r.stdout, r.stderr, want)
	}
}

// R-VN5L-PXIS: an unknown type argument of type, add, route set and route
// remove gets the unknown-type diagnostic.
func TestUnknownType(t *testing.T) {
	want := "event: unknown type 'file.vanished'\n\nsee 'event types' for the known types\n"
	lines := [][]string{
		{"type", "file.vanished"},
		{"add", "file.vanished", "scanner", pathBody},
		{"route", "set", "file.vanished", "alpha"},
		{"route", "remove", "file.vanished"},
	}
	for _, args := range lines {
		e := newEnv(t)
		r := e.run(args...)
		if r.stderr != want || r.stdout != "" || r.code != 2 {
			t.Errorf("Run(%q) = %d, stdout %q, stderr %q", args, r.code, r.stdout, r.stderr)
		}
	}
}

// R-VODI-3P9H: a name is valid exactly when it is non-empty and every byte
// is an ASCII letter, digit, '.', '_' or '-'.
func TestNameValidity(t *testing.T) {
	valid := []string{"a", "Z", "0", ".", "_", "-", "alpha-Bravo_9.x", "-lead", "..."}
	invalid := []string{"", "al pha", "a/b", "a:b", "caf\xc3\xa9", "a\x00b", "a+b", "a@b", "tab\tx"}
	for _, name := range valid {
		e := newEnv(t)
		if r := e.run("route", "set", "file.arrived", name); r.code != 0 {
			t.Errorf("agent %q rejected: %d %q", name, r.code, r.stderr)
		}
		if r := e.run("add", "file.arrived", name, pathBody); r.code != 0 {
			t.Errorf("source %q rejected: %d %q", name, r.code, r.stderr)
		}
	}
	for _, name := range invalid {
		e := newEnv(t)
		if r := e.run("route", "set", "file.arrived", name); r.code != 2 ||
			!strings.HasPrefix(r.stderr, "event: invalid agent name '") {
			t.Errorf("agent %q accepted: %d %q", name, r.code, r.stderr)
		}
		if r := e.run("add", "file.arrived", name, pathBody); r.code != 2 ||
			!strings.HasPrefix(r.stderr, "event: invalid source '") {
			t.Errorf("source %q accepted: %d %q", name, r.code, r.stderr)
		}
	}
}

// R-VPLE-HH06: an invalid agent of take, route set, route default and
// __wake gets the invalid-agent diagnostic.
func TestInvalidAgent(t *testing.T) {
	cases := []struct {
		args  []string
		agent string
	}{
		{[]string{"take", "al pha"}, "al pha"},
		{[]string{"route", "set", "file.arrived", "alpha bravo"}, "alpha bravo"},
		{[]string{"route", "default", "a/b"}, "a/b"},
		{[]string{"__wake", "x:y"}, "x:y"},
		{[]string{"take", ""}, ""},
	}
	for _, c := range cases {
		e := newEnv(t)
		r := e.run(c.args...)
		want := "event: invalid agent name '" + c.agent + "'\n\n" + nameDetail + "\n"
		if r.stderr != want || r.stdout != "" || r.code != 2 {
			t.Errorf("Run(%q) = %d, stdout %q, stderr %q; want %q", c.args, r.code, r.stdout, r.stderr, want)
		}
	}
}

// R-VQTA-V8QV: an invalid source of add gets the invalid-source diagnostic.
func TestInvalidSource(t *testing.T) {
	e := newEnv(t)
	r := e.run("add", "file.arrived", "my scanner", pathBody)
	want := "event: invalid source 'my scanner'\n\n" + nameDetail + "\n"
	if r.stderr != want || r.stdout != "" || r.code != 2 {
		t.Errorf("Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

// R-VS17-90HK: a body the type rejects gets the invalid-body diagnostic
// with Validate's error text as detail.
func TestInvalidBody(t *testing.T) {
	typ, ok := types.Lookup("file.arrived")
	if !ok {
		t.Fatal("file.arrived not known")
	}
	for _, body := range []string{"not json", `["/x"]`, `{"path":""}`, `{"path":"/x","size":1}`, `{"label":"x"}`} {
		_, verr := typ.Validate(body)
		if verr == nil {
			t.Fatalf("Validate(%q) accepted", body)
		}
		e := newEnv(t)
		r := e.run("add", "file.arrived", "scanner", body)
		want := "event: invalid body for file.arrived\n\n" + verr.Error() + "\n"
		if r.stderr != want || r.stdout != "" || r.code != 2 {
			t.Errorf("body %q: Run = %d, stdout %q, stderr %q; want %q", body, r.code, r.stdout, r.stderr, want)
		}
	}
}

// R-NQWL-WB1S: caller text in a diagnostic line has its control bytes
// written as \xHH; every other byte, and Validate's detail, as given.
func TestDiagnosticEscaping(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"take", "al\npha"}, `event: invalid agent name 'al\x0apha'` + "\n\n" + nameDetail + "\n"},
		{[]string{"route", "default", "a\x7fb"}, `event: invalid agent name 'a\x7fb'` + "\n\n" + nameDetail + "\n"},
		{[]string{"add", "file.arrived", "sc\x1fan", pathBody}, `event: invalid source 'sc\x1fan'` + "\n\n" + nameDetail + "\n"},
		{[]string{"bo\x7fgus"}, usageDiag(`event: unknown command 'bo\x7fgus'`)},
		{[]string{"caf\xc3\xa9 x"}, usageDiag("event: unknown command 'caf\xc3\xa9 x'")},
		{[]string{"route", "se\rt"}, usageDiag(`event: unknown command 'route se\x0dt'`)},
		{[]string{"--bo\tgus"}, usageDiag(`event: unknown option '--bo\x09gus'`)},
		{[]string{"list", "x\x1by"}, usageDiag(`event: unexpected argument 'x\x1by' for 'list'`)},
		{[]string{"type", "file\narrived"}, `event: unknown type 'file\x0aarrived'` + "\n\nsee 'event types' for the known types\n"},
	}
	for _, c := range cases {
		e := newEnv(t)
		r := e.run(c.args...)
		if r.stderr != c.want || r.code != 2 {
			t.Errorf("Run(%q) = %d, stderr %q; want %q", c.args, r.code, r.stderr, c.want)
		}
	}

	// Validate's detail line is written as Validate returns it.
	typ, _ := types.Lookup("file.arrived")
	body := "{\"a\\nb\":\"x\"}"
	_, verr := typ.Validate(body)
	if verr == nil {
		t.Fatal("Validate accepted an unknown field")
	}
	e := newEnv(t)
	r := e.run("add", "file.arrived", "scanner", body)
	if want := "event: invalid body for file.arrived\n\n" + verr.Error() + "\n"; r.stderr != want {
		t.Errorf("stderr %q, want %q", r.stderr, want)
	}
}

// R-VUH0-0JYY: an exit-1 diagnostic is its one line on stderr; for a
// missing state directory, a busy queue and a missing route stdout is empty.
func TestExitOneShape(t *testing.T) {
	t.Run("no state directory", func(t *testing.T) {
		e := newEnv(t)
		e.vars = map[string]string{}
		r := e.run("list")
		if r.stderr != "event: no state directory: set XDG_STATE_HOME or HOME\n" || r.stdout != "" || r.code != 1 {
			t.Errorf("Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
		}
	})
	t.Run("busy", func(t *testing.T) {
		e := newEnv(t)
		e.hold()
		r := e.run("route", "default", "alpha")
		if r.stderr != "event: the queue stayed busy for 10s\n" || r.stdout != "" || r.code != 1 {
			t.Errorf("Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
		}
	})
	t.Run("missing route", func(t *testing.T) {
		e := newEnv(t)
		r := e.run("route", "remove", "file.arrived")
		if r.stderr != "event: no route for 'file.arrived'\n" || r.stdout != "" || r.code != 1 {
			t.Errorf("Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
		}
	})
	t.Run("queue fails after opening", func(t *testing.T) {
		e := newEnv(t)
		// A database that claims to hold a queue but has no tables: it
		// opens, and then every use of it fails.
		if err := os.MkdirAll(filepath.Dir(e.dbPath()), 0o700); err != nil {
			t.Fatal(err)
		}
		db, err := sql.Open("sqlite", "file:"+e.dbPath())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(context.Background(), "PRAGMA user_version = 1"); err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"list"}, {"routes"}, {"route", "default", "alpha"}} {
			r := e.run(args...)
			if r.code != 1 || r.stdout != "" || !strings.HasPrefix(r.stderr, "event: ") ||
				strings.Count(r.stderr, "\n") != 1 || !strings.HasSuffix(r.stderr, "\n") {
				t.Errorf("Run(%q) = %d, stdout %q, stderr %q; want one line, exit 1", args, r.code, r.stdout, r.stderr)
			}
		}
	})
	t.Run("taken events not written", func(t *testing.T) {
		e := newEnv(t)
		e.mustRun("route", "set", "file.arrived", "alpha")
		e.mustRun("add", "file.arrived", "scanner", pathBody)
		stderr, code := e.runTo(&failWriter{}, "take", "alpha")
		if stderr != "event: cannot write the taken events\n" || code != 1 {
			t.Errorf("Run = %d, stderr %q", code, stderr)
		}
	})
}
