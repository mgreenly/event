package cli_test

import (
	"strings"
	"testing"
)

// R-GY4G-EQ2P: a failed write of a command's product leaves exactly the
// cannot-write diagnostic on stderr and exits 1.
func TestOutputWriteFailure(t *testing.T) {
	cases := []struct {
		prep func(e *env)
		args []string
	}{
		{nil, []string{}},
		{nil, []string{"help"}},
		{nil, []string{"--help"}},
		{nil, []string{"take", "alpha", "-h"}},
		{nil, []string{"--version"}},
		{nil, []string{"types"}},
		{nil, []string{"type", "file.arrived"}},
		{nil, []string{"add", "file.arrived", "scanner", pathBody}},
		{func(e *env) { e.mustRun("route", "default", "alpha") }, []string{"add", "file.arrived", "scanner", pathBody}},
		{func(e *env) { e.mustRun("add", "file.arrived", "scanner", pathBody) }, []string{"list"}},
		{func(e *env) { e.mustRun("route", "set", "file.arrived", "alpha") }, []string{"routes"}},
		{func(e *env) { e.mustRun("route", "default", "alpha") }, []string{"routes"}},
	}
	for _, c := range cases {
		t.Run(strings.Join(c.args, " "), func(t *testing.T) {
			e := newEnv(t)
			if c.prep != nil {
				c.prep(e)
			}
			stderr, code := e.runTo(&failWriter{}, c.args...)
			if stderr != "event: cannot write the output\n" || code != 1 {
				t.Errorf("Run = %d, stderr %q", code, stderr)
			}
		})
	}
}
