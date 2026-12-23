package cli_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/mgreenly/event/internal/wake"
)

// answer is a fake claude whose send answers with sent.
func answer(sent string) func(c call) ([]byte, error) {
	return func(call) ([]byte, error) { return []byte(sent), nil }
}

// R-XEKD-M02W: __wake makes through d.Runner exactly the calls wake.Send
// makes with the temporary directory d.Getenv gives.
func TestWakeCallsLikeSend(t *testing.T) {
	cases := []struct {
		name    string
		respond func(c call) ([]byte, error)
	}{
		{"sent", answer("SENT")},
		{"unconfirmed", answer("FAILED")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.runner.respond = c.respond
			e.mustRun("__wake", "alpha")

			direct := &runner{respond: c.respond}
			_ = wake.Send(direct, wake.TempDir(e.getenv), "alpha")
			if got, want := e.runner.calls(), direct.calls(); !reflect.DeepEqual(got, want) || len(want) == 0 {
				t.Errorf("calls\ngot  %+v\nwant %+v", got, want)
			}
		})
	}
	t.Run("no TMPDIR", func(t *testing.T) {
		e := newEnv(t)
		delete(e.vars, "TMPDIR")
		e.runner.respond = answer("SENT")
		e.mustRun("__wake", "alpha")
		direct := &runner{respond: answer("SENT")}
		_ = wake.Send(direct, wake.TempDir(e.getenv), "alpha")
		if got, want := e.runner.calls(), direct.calls(); !reflect.DeepEqual(got, want) {
			t.Errorf("calls\ngot  %+v\nwant %+v", got, want)
		}
	})
}

// R-8R92-YM0J: __wake writes nothing, starts nothing and exits 0 whatever
// the send's outcome.
func TestWakeIsSilent(t *testing.T) {
	cases := []struct {
		name    string
		respond func(c call) ([]byte, error)
	}{
		{"sent", answer("SENT")},
		{"runner error", func(call) ([]byte, error) { return nil, errors.New("claude: not found") }},
		{"unconfirmed", answer("FAILED")},
	}
	for _, c := range cases {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			e := newEnv(t)
			e.runner.respond = c.respond
			r := e.run("__wake", "alpha")
			if r.stdout != "" || r.stderr != "" || r.code != 0 {
				t.Errorf("Run = %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
			}
			if got := e.starter.calls(); len(got) != 0 {
				t.Errorf("Start called with %q", got)
			}
		})
	}
}
