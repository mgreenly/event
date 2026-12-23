package wake_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mgreenly/event/internal/wake"
)

type reply struct {
	out []byte
	err error
}

type call struct {
	dir  string
	name string
	args []string
	// at is the clock at the moment of the call; hasDeadline and deadline
	// are what ctx.Deadline returned then.
	at          time.Time
	hasDeadline bool
	deadline    time.Time
}

// fakeRunner records each call and answers from script, in order.
type fakeRunner struct {
	t      *testing.T
	script []reply
	calls  []call
}

func (f *fakeRunner) Run(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	now := time.Now()
	dl, ok := ctx.Deadline()
	f.calls = append(f.calls, call{dir: dir, name: name, args: slices.Clone(args), hasDeadline: ok, deadline: dl, at: now})
	i := len(f.calls) - 1
	if i >= len(f.script) {
		f.t.Errorf("unexpected call %d: %s %v", i+1, name, args)
		return nil, errors.New("unexpected call")
	}
	return f.script[i].out, f.script[i].err
}

// deadlineWithin reports whether c's deadline was no later than limit after
// the moment of the call and later than limit less one second after it.
func deadlineWithin(c call, limit time.Duration) bool {
	if !c.hasDeadline {
		return false
	}
	return !c.deadline.After(c.at.Add(limit)) && c.deadline.After(c.at.Add(limit-time.Second))
}

func runSend(t *testing.T, script ...reply) (*fakeRunner, error) {
	t.Helper()
	f := &fakeRunner{t: t, script: script}
	return f, wake.Send(f, "/some/dir", "alpha")
}

// R-8JXO-NZKD
func TestSendCall(t *testing.T) {
	f, _ := runSend(t, reply{out: []byte("SENT")})
	if len(f.calls) != 1 {
		t.Fatalf("%d calls, want 1", len(f.calls))
	}
	c := f.calls[0]
	want := []string{"-p", "-n", "events", "--model", "haiku", "--no-session-persistence", "--tools", "SendMessage,ToolSearch", "--", wake.Prompt("alpha")}
	if c.dir != "/some/dir" || c.name != "claude" || !slices.Equal(c.args, want) {
		t.Fatalf("call = %q %q %q", c.dir, c.name, c.args)
	}
}

// R-8L5L-1RB2
func TestSendDeadline(t *testing.T) {
	f, _ := runSend(t, reply{out: []byte("SENT")})
	if len(f.calls) != 1 {
		t.Fatalf("%d calls, want 1", len(f.calls))
	}
	if c := f.calls[0]; !deadlineWithin(c, wake.SendLimit) {
		t.Fatalf("call deadline %v (set %v) not within SendLimit of %v", c.deadline, c.hasDeadline, c.at)
	}
}

// R-8MDH-FJ1R
func TestSendNeverRetries(t *testing.T) {
	replies := []reply{
		{out: []byte("SENT")},
		{out: []byte("FAILED")},
		{out: nil},
		{err: errors.New("session failed")},
		{out: []byte("SENT"), err: errors.New("session failed")},
	}
	for _, r := range replies {
		f, _ := runSend(t, r, r, r)
		if len(f.calls) != 1 {
			t.Errorf("reply %q/%v: %d calls, want 1", r.out, r.err, len(f.calls))
		}
	}
}

// R-8NLD-TASG
func TestSendConfirmed(t *testing.T) {
	for _, out := range []string{"SENT", "SENT\n", "  \n SENT \n", "SENT: delivered", "SENTENCE"} {
		if _, err := runSend(t, reply{out: []byte(out)}); err != nil {
			t.Errorf("answer %q: Send = %v, want nil", out, err)
		}
	}
}

// R-8OTA-72J5
func TestSendNotConfirmed(t *testing.T) {
	answers := []string{"", "  \n", "FAILED", "FAILED: not SENT", "sent", "Sent", "I SENT it", "S ENT",
		"No agent named alpha is reachable."}
	for _, out := range answers {
		if _, err := runSend(t, reply{out: []byte(out)}); !errors.Is(err, wake.ErrNotConfirmed) {
			t.Errorf("answer %q: Send = %v, want ErrNotConfirmed", out, err)
		}
	}
}

// R-8Q16-KU9U
func TestSendFails(t *testing.T) {
	for _, out := range []string{"SENT", "", "FAILED"} {
		boom := errors.New("session failed")
		if _, err := runSend(t, reply{out: []byte(out), err: boom}); !errors.Is(err, boom) {
			t.Errorf("stdout %q: Send = %v, want it to wrap the runner's error", out, err)
		}
	}
}
