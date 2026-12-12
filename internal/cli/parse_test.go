package cli_test

import (
	"strings"
	"testing"

	"github.com/mgreenly/event/internal/queue"
)

// usageCase is a command line and the first line of the usage diagnostic
// it must get.
type usageCase struct {
	args []string
	want string
}

// checkUsage runs each case on a fresh home and checks it gets exactly its
// usage diagnostic.
func checkUsage(t *testing.T, cases []usageCase) {
	t.Helper()
	for _, c := range cases {
		e := newEnv(t)
		r := e.run(c.args...)
		if r.stderr != usageDiag(c.want) || r.stdout != "" || r.code != 2 {
			t.Errorf("Run(%q) = %d, stdout %q, stderr %q; want stderr %q", c.args, r.code, r.stdout, r.stderr, usageDiag(c.want))
		}
	}
}

// R-VVOW-EBPN: a first word that is not a command is an unknown command.
func TestUnknownCommand(t *testing.T) {
	checkUsage(t, []usageCase{
		{[]string{"bogus"}, "event: unknown command 'bogus'"},
		{[]string{"version"}, "event: unknown command 'version'"},
		{[]string{"Take", "alpha"}, "event: unknown command 'Take'"},
		{[]string{"wake", "alpha"}, "event: unknown command 'wake'"},
	})
}

// R-VWWS-S3GC: a word after route that is not a subcommand is an unknown
// command.
func TestUnknownRouteSubcommand(t *testing.T) {
	checkUsage(t, []usageCase{
		{[]string{"route", "clear"}, "event: unknown command 'route clear'"},
		{[]string{"route", "SET", "file.arrived", "alpha"}, "event: unknown command 'route SET'"},
	})
}

// R-VY4P-5V71: a dash word before the first positional argument is an
// option, and an undefined one is an unknown option.
func TestUnknownOption(t *testing.T) {
	checkUsage(t, []usageCase{
		{[]string{"--bogus"}, "event: unknown option '--bogus'"},
		{[]string{"--key", "x"}, "event: unknown option '--key'"},
		{[]string{"-"}, "event: unknown option '-'"},
		{[]string{"--"}, "event: unknown option '--'"},
		{[]string{"--version", "--version"}, "event: unknown option '--version'"},
		{[]string{"list", "--bogus"}, "event: unknown option '--bogus'"},
		{[]string{"types", "-v"}, "event: unknown option '-v'"},
		{[]string{"take", "-v", "alpha"}, "event: unknown option '-v'"},
		{[]string{"take", "--key", "k", "alpha"}, "event: unknown option '--key'"},
		{[]string{"route", "-x", "set", "file.arrived", "alpha"}, "event: unknown option '-x'"},
		{[]string{"route", "set", "-x", "file.arrived", "alpha"}, "event: unknown option '-x'"},
		{[]string{"add", "--key=k", "file.arrived", "scanner", pathBody}, "event: unknown option '--key=k'"},
		{[]string{"add", "--", "file.arrived", "scanner", pathBody}, "event: unknown option '--'"},
		{[]string{"add", "-", "file.arrived", "scanner", pathBody}, "event: unknown option '-'"},
		{[]string{"add", "--key", "k", "--version", "file.arrived", "scanner", pathBody}, "event: unknown option '--version'"},
	})
}

// R-GPL5-QBVU: after the first positional argument every word is
// positional, and the first one too many is an unexpected argument.
func TestUnexpectedArgument(t *testing.T) {
	checkUsage(t, []usageCase{
		{[]string{"--version", "x"}, "event: unexpected argument 'x' for '--version'"},
		{[]string{"help", "x"}, "event: unexpected argument 'x' for 'help'"},
		{[]string{"types", "x"}, "event: unexpected argument 'x' for 'types'"},
		{[]string{"type", "file.arrived", "x", "y"}, "event: unexpected argument 'x' for 'type'"},
		{[]string{"add", "file.arrived", "scanner", pathBody, "urgent"}, "event: unexpected argument 'urgent' for 'add'"},
		{[]string{"add", "file.arrived", "scanner", pathBody, "--key", "k"}, "event: unexpected argument '--key' for 'add'"},
		{[]string{"take", "alpha", "bravo"}, "event: unexpected argument 'bravo' for 'take'"},
		{[]string{"take", "alpha", "--bogus"}, "event: unexpected argument '--bogus' for 'take'"},
		{[]string{"list", "alpha"}, "event: unexpected argument 'alpha' for 'list'"},
		{[]string{"routes", "all"}, "event: unexpected argument 'all' for 'routes'"},
		{[]string{"route", "set", "file.arrived", "alpha", "charlie"}, "event: unexpected argument 'charlie' for 'route set'"},
		{[]string{"route", "remove", "file.arrived", "bravo"}, "event: unexpected argument 'bravo' for 'route remove'"},
		{[]string{"route", "default", "alpha", "bravo"}, "event: unexpected argument 'bravo' for 'route default'"},
		{[]string{"route", "set", "file.arrived", "-x", "-y"}, "event: unexpected argument '-y' for 'route set'"},
		{[]string{"__wake", "alpha", "bravo"}, "event: unexpected argument 'bravo' for '__wake'"},
	})
}

// R-7PEX-0O9E: the word after --key is its value whatever it begins with.
func TestKeyValueTakenWhole(t *testing.T) {
	for _, key := range []string{"--dash-key", "-x", "--key", "-"} {
		e := newEnv(t)
		e.mustRun("route", "set", "file.arrived", "alpha")
		first := e.run("add", "--key", key, "file.arrived", "scanner", pathBody)
		if first.code != 0 || first.stdout == "" {
			t.Fatalf("key %q: first add = %d, stdout %q, stderr %q", key, first.code, first.stdout, first.stderr)
		}
		again := e.run("add", "--key", key, "file.arrived", "downloads", `{"path":"/other"}`)
		if again.code != 0 || again.stdout != "" || again.stderr != "" {
			t.Errorf("key %q: repeated add = %d, stdout %q, stderr %q", key, again.code, again.stdout, again.stderr)
		}
		if n := len(e.entries()); n != 1 {
			t.Errorf("key %q: %d events, want 1", key, n)
		}
	}
}

// R-W1SE-B6F4: the last --key given is the key the event is recorded
// under.
func TestLastKeyWins(t *testing.T) {
	e := newEnv(t)
	e.mustRun("route", "set", "file.arrived", "alpha")
	e.mustRun("add", "--key", "first", "--key", "second", "file.arrived", "scanner", pathBody)
	if r := e.mustRun("add", "--key", "second", "file.arrived", "scanner", pathBody); r.stdout != "" {
		t.Errorf("add under the last key recorded a new event: %q", r.stdout)
	}
	if r := e.mustRun("add", "--key", "first", "file.arrived", "scanner", pathBody); r.stdout == "" {
		t.Error("add under the overridden key recorded nothing")
	}
	if n := len(e.entries()); n != 2 {
		t.Errorf("%d events, want 2", n)
	}
}

// R-W30A-OY5T: --key as the last word or with an empty value needs a
// value.
func TestKeyNeedsValue(t *testing.T) {
	checkUsage(t, []usageCase{
		{[]string{"add", "--key"}, "event: option '--key' needs a value"},
		{[]string{"add", "--key", "", "file.arrived", "scanner", pathBody}, "event: option '--key' needs a value"},
		{[]string{"add", "--key", "k", "--key"}, "event: option '--key' needs a value"},
	})
}

// R-W487-2PWI: type with no argument.
func TestTypeMissingName(t *testing.T) {
	checkUsage(t, []usageCase{{[]string{"type"}, "event: missing <name> for 'type'"}})
}

// R-W5G3-GHN7: take with no argument.
func TestTakeMissingAgent(t *testing.T) {
	checkUsage(t, []usageCase{{[]string{"take"}, "event: missing <agent> for 'take'"}})
}

// R-W6NZ-U9DW: __wake with no argument.
func TestWakeMissingAgent(t *testing.T) {
	checkUsage(t, []usageCase{{[]string{"__wake"}, "event: missing <agent> for '__wake'"}})
}

// R-W7VW-814L: route with no subcommand.
func TestRouteMissingSubcommand(t *testing.T) {
	checkUsage(t, []usageCase{{[]string{"route"}, "event: missing <subcommand> for 'route'"}})
}

// R-W93S-LSVA: route set with no argument, then with one.
func TestRouteSetMissing(t *testing.T) {
	checkUsage(t, []usageCase{
		{[]string{"route", "set"}, "event: missing <type> for 'route set'"},
		{[]string{"route", "set", "file.arrived"}, "event: missing <agent> for 'route set'"},
	})
}

// R-WABO-ZKLZ: route remove with no argument.
func TestRouteRemoveMissing(t *testing.T) {
	checkUsage(t, []usageCase{{[]string{"route", "remove"}, "event: missing <type> for 'route remove'"}})
}

// R-WBJL-DCCO: route default with no argument.
func TestRouteDefaultMissing(t *testing.T) {
	checkUsage(t, []usageCase{{[]string{"route", "default"}, "event: missing <agent> for 'route default'"}})
}

// R-WCRH-R43D: add names the first missing argument.
func TestAddMissing(t *testing.T) {
	checkUsage(t, []usageCase{
		{[]string{"add"}, "event: missing <type> for 'add'"},
		{[]string{"add", "file.arrived"}, "event: missing <source> for 'add'"},
		{[]string{"add", "file.arrived", "scanner"}, "event: missing <body> for 'add'"},
		{[]string{"add", "--key", "k", "file.arrived", "scanner"}, "event: missing <body> for 'add'"},
	})
}

// R-WF7A-INKR: options left to right, then missing, then extra, then type,
// then names, then body; only the first failure is reported.
func TestCheckOrder(t *testing.T) {
	typeDiag := func(name string) string {
		return "event: unknown type '" + name + "'\n\nsee 'event types' for the known types\n"
	}
	cases := []struct {
		args []string
		want string
	}{
		// options, left to right
		{[]string{"add", "--bogus", "--key"}, usageDiag("event: unknown option '--bogus'")},
		{[]string{"add", "--key", "", "--bogus"}, usageDiag("event: option '--key' needs a value")},
		// options before a missing argument
		{[]string{"add", "--bogus"}, usageDiag("event: unknown option '--bogus'")},
		{[]string{"take", "--bogus"}, usageDiag("event: unknown option '--bogus'")},
		{[]string{"route", "-x"}, usageDiag("event: unknown option '-x'")},
		// a missing argument before the type
		{[]string{"add", "file.vanished"}, usageDiag("event: missing <source> for 'add'")},
		{[]string{"route", "set", "file.vanished"}, usageDiag("event: missing <agent> for 'route set'")},
		// an extra argument before the type and the names
		{[]string{"type", "file.vanished", "extra"}, usageDiag("event: unexpected argument 'extra' for 'type'")},
		{[]string{"take", "bad name", "extra"}, usageDiag("event: unexpected argument 'extra' for 'take'")},
		{[]string{"add", "file.vanished", "bad src", "not json", "extra"}, usageDiag("event: unexpected argument 'extra' for 'add'")},
		// the type before the names and the body
		{[]string{"add", "file.vanished", "bad src", "not json"}, typeDiag("file.vanished")},
		{[]string{"route", "set", "file.vanished", "bad agent"}, typeDiag("file.vanished")},
		// the names before the body
		{[]string{"add", "file.arrived", "bad src", "not json"}, "event: invalid source 'bad src'\n\n" + nameDetail + "\n"},
	}
	for _, c := range cases {
		e := newEnv(t)
		r := e.run(c.args...)
		if r.stderr != c.want || r.code != 2 {
			t.Errorf("Run(%q) = %d, stderr %q; want %q", c.args, r.code, r.stderr, c.want)
		}
	}
}

// R-WGF6-WFBG: a command that exits 2 creates no state, changes nothing
// and starts nothing.
func TestUsageChangesNothing(t *testing.T) {
	lines := [][]string{
		{"bogus"},
		{"--bogus"},
		{"add", "file.arrived", "scanner", "not json"},
		{"add", "file.arrived", "bad src", pathBody},
		{"add", "file.vanished", "scanner", pathBody},
		{"add", "--key", "", "file.arrived", "scanner", pathBody},
		{"add", "file.arrived", "scanner", pathBody, "extra"},
		{"take", "bad name"},
		{"take", "alpha", "extra"},
		{"list", "extra"},
		{"routes", "extra"},
		{"route", "set", "file.arrived", "bad agent"},
		{"route", "remove", "file.vanished"},
		{"route", "default", "bad agent"},
		{"route", "clear"},
		{"__wake", "bad agent"},
		{"__wake", "alpha", "extra"},
	}
	t.Run("no queue yet", func(t *testing.T) {
		for _, args := range lines {
			e := newEnv(t)
			if r := e.run(args...); r.code != 2 {
				t.Fatalf("Run(%q) = %d, want 2", args, r.code)
			}
			if e.stateExists() {
				t.Errorf("Run(%q) created the state directory", args)
			}
			e.checkUntouched()
		}
	})
	t.Run("existing queue", func(t *testing.T) {
		e := newEnv(t)
		e.with(func(q *queue.Queue) error {
			if err := q.SetRoute("file.arrived", "alpha"); err != nil {
				return err
			}
			if err := q.SetDefault("bravo"); err != nil {
				return err
			}
			_, err := q.Add("file.arrived", "scanner", "k1", pathBody)
			return err
		})
		before := e.snapshot()
		for _, args := range lines {
			if r := e.run(args...); r.code != 2 {
				t.Fatalf("Run(%q) = %d, want 2", args, r.code)
			}
		}
		if after := e.snapshot(); after != before {
			t.Errorf("queue changed:\nbefore %s\nafter  %s", before, strings.TrimSpace(after))
		}
		e.checkUntouched()
	})
}
