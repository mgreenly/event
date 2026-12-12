package cli_test

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/mgreenly/event/internal/cli"
	"github.com/mgreenly/event/internal/wake"
)

// R-VAYL-W83U: Deps has the declared fields with the declared types.
func TestDepsFields(t *testing.T) {
	var out, errOut bytes.Buffer
	var stdout, stderr io.Writer = &out, &errOut
	var st wake.Starter = &starter{}
	var rn wake.Runner = &runner{}
	d := cli.Deps{
		Stdout:  stdout,
		Stderr:  stderr,
		Getenv:  func(string) string { return "" },
		Now:     func() time.Time { return base },
		Sleep:   func(time.Duration) {},
		Starter: st,
		Runner:  rn,
	}
	// Each field read back is used as its declared type.
	if _, err := io.WriteString(d.Stdout, ""); err != nil {
		t.Fatal(err)
	}
	if d.Getenv("HOME") != "" || !d.Now().Equal(base) {
		t.Fatal("Getenv or Now not as given")
	}
	d.Sleep(0)
	if err := d.Starter.Start("alpha"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Runner.Run(context.Background(), "", "claude"); err != nil {
		t.Fatal(err)
	}
	if code := cli.Run([]string{"types"}, d); code != 0 || out.Len() == 0 {
		t.Fatalf("Run with the declared Deps = %d, stdout %q", code, out.String())
	}
}

// runFunc is Run's declared signature.
type runFunc func([]string, cli.Deps) int

// R-VC6I-9ZUJ: Run takes the arguments without the program name and
// returns the exit code.
func TestRunSignature(t *testing.T) {
	run := runFunc(cli.Run)
	e := newEnv(t)
	var out, errOut bytes.Buffer
	if code := run([]string{"bogus"}, e.deps(&out, &errOut)); code != 2 {
		t.Errorf("Run(bogus) = %d, want 2", code)
	}
	// The first word is a command, not a program name.
	out.Reset()
	errOut.Reset()
	if code := run([]string{"types"}, e.deps(&out, &errOut)); code != 0 || errOut.Len() != 0 {
		t.Errorf("Run(types) = %d, stderr %q", code, errOut.String())
	}
}

// R-VDEE-NRL8: Help is an exported string constant: the help text.
func TestHelpConstant(t *testing.T) {
	const h string = cli.Help
	if strings.TrimSpace(h) == "" {
		t.Fatal("Help is empty")
	}
}

// R-7O70-MWIP: every declared form of the command line is accepted.
func TestCommandLineForms(t *testing.T) {
	e := newEnv(t)
	forms := [][]string{
		{"help"},
		{"--version"},
		{"types"},
		{"type", "file.arrived"},
		{"route", "set", "file.arrived", "alpha"},
		{"route", "default", "bravo"},
		{"add", "--key", "k1", "file.arrived", "scanner", pathBody},
		{"add", "file.arrived", "scanner", pathBody},
		{"routes"},
		{"list"},
		{"take", "alpha"},
		{"route", "remove", "file.arrived"},
		{"__wake", "alpha"},
		{"--help"},
		{"-h"},
		{"list", "--help"},
		{"route", "set", "-h"},
	}
	for _, f := range forms {
		if r := e.run(f...); r.code != 0 {
			t.Errorf("Run(%q) = %d, stderr %q", f, r.code, r.stderr)
		}
	}
}
