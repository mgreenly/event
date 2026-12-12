package cli_test

import (
	"strings"
	"testing"

	"github.com/mgreenly/event/internal/cli"
	"github.com/mgreenly/event/internal/version"
)

// R-VFU7-FB2M: no arguments, help, --help or -h anywhere print Help.
func TestHelpForms(t *testing.T) {
	lines := [][]string{
		{},
		{"help"},
		{"--help"},
		{"-h"},
		{"take", "alpha", "-h"},
		{"add", "--help"},
		{"--bogus", "--help"},
	}
	for _, args := range lines {
		e := newEnv(t)
		r := e.run(args...)
		if r.stdout != cli.Help || r.stderr != "" || r.code != 0 {
			t.Errorf("Run(%q) = %d, stdout is Help: %v, stderr %q", args, r.code, r.stdout == cli.Help, r.stderr)
		}
	}
}

// R-VH23-T2TB: a line carrying --help or -h does nothing else: no check,
// no queue, no change, no starter or runner.
func TestHelpWinsOverTheLine(t *testing.T) {
	lines := [][]string{
		{"add", "file.arrived", "scanner", pathBody, "-h"},
		{"route", "set", "file.arrived", "alpha", "--help"},
		{"route", "default", "alpha", "-h"},
		{"take", "alpha", "--help"},
		{"list", "-h"},
		{"bogus", "-h"},
		{"take", "bad name", "extra", "--help"},
		{"add", "--key", "--help"},
		{"__wake", "alpha", "-h"},
	}
	for _, args := range lines {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			e := newEnv(t)
			e.runner.respond = func(call) ([]byte, error) { return []byte("SENT"), nil }
			r := e.run(args...)
			if r.code != 0 || r.stdout != cli.Help || r.stderr != "" {
				t.Errorf("Run = %d, stdout is Help: %v, stderr %q", r.code, r.stdout == cli.Help, r.stderr)
			}
			if e.stateExists() {
				t.Error("the state directory was created")
			}
			e.checkUntouched()
		})
	}
	t.Run("existing queue unchanged", func(t *testing.T) {
		e := newEnv(t)
		e.mustRun("route", "set", "file.arrived", "alpha")
		e.mustRun("add", "file.arrived", "scanner", pathBody)
		before := e.snapshot()
		e.starter.agents = nil
		for _, args := range [][]string{
			{"take", "alpha", "-h"},
			{"route", "remove", "file.arrived", "--help"},
			{"add", "file.arrived", "scanner", pathBody, "--help"},
		} {
			if r := e.run(args...); r.code != 0 {
				t.Errorf("Run(%q) = %d", args, r.code)
			}
		}
		if after := e.snapshot(); after != before {
			t.Errorf("queue changed:\nbefore %s\nafter  %s", before, after)
		}
		e.checkUntouched()
	})
}

// R-VIA0-6UK0: Help does not mention the hidden command.
func TestHelpHidesWake(t *testing.T) {
	if strings.Contains(cli.Help, "__wake") {
		t.Error("Help contains __wake")
	}
}

// R-VJHW-KMAP: --version prints version.Version and a newline.
func TestVersionFlag(t *testing.T) {
	e := newEnv(t)
	r := e.run("--version")
	if r.stdout != version.Version+"\n" || r.stderr != "" || r.code != 0 {
		t.Errorf("Run(--version) = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

// R-2JMI-3BOS: a word after --version is an unexpected argument unless a
// dash word comes first, which is an unknown option.
func TestVersionExtraWord(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--version", "foo"}, "event: unexpected argument 'foo' for '--version'"},
		{[]string{"--version", "foo", "-x"}, "event: unexpected argument 'foo' for '--version'"},
		{[]string{"--version", "foo", "bar"}, "event: unexpected argument 'foo' for '--version'"},
		{[]string{"--version", "-x", "foo"}, "event: unknown option '-x'"},
	}
	for _, c := range cases {
		e := newEnv(t)
		r := e.run(c.args...)
		if r.stderr != usageDiag(c.want) || r.stdout != "" || r.code != 2 {
			t.Errorf("Run(%q) = %d, stdout %q, stderr %q; want stderr %q", c.args, r.code, r.stdout, r.stderr, usageDiag(c.want))
		}
	}
}
