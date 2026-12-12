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

const listing = `[{"name":"alpha","kind":"interactive"}]`

func runSend(t *testing.T, script ...reply) (*fakeRunner, error) {
	t.Helper()
	f := &fakeRunner{t: t, script: script}
	return f, wake.Send(f, "/some/dir", "alpha")
}

// R-QPQW-5J9D
func TestSendListsAgentsFirst(t *testing.T) {
	f, _ := runSend(t, reply{out: []byte("[]")})
	if len(f.calls) == 0 {
		t.Fatal("no call made")
	}
	c := f.calls[0]
	if c.dir != "/some/dir" || c.name != "claude" || !slices.Equal(c.args, []string{"agents", "--json"}) {
		t.Fatalf("first call = %q %q %q", c.dir, c.name, c.args)
	}
}

// R-QVUE-2DYU
func TestSendListingDeadline(t *testing.T) {
	f, _ := runSend(t, reply{out: []byte("[]")})
	if len(f.calls) == 0 {
		t.Fatal("no call made")
	}
	if c := f.calls[0]; !deadlineWithin(c, wake.CheckLimit) {
		t.Fatalf("first call deadline %v (set %v) not within CheckLimit of %v", c.deadline, c.hasDeadline, c.at)
	}
}

var runningListings = map[string]string{
	"single":               `[{"name":"alpha","kind":"interactive"}]`,
	"surrounding space":    " \n\t" + `[{"name":"alpha","kind":"interactive"}]` + "\n \r\n",
	"other members":        `[{"id":7,"kind":"interactive","cwd":"/x","name":"alpha","extra":{"name":"no"}}]`,
	"among others":         `[{"name":"bravo","kind":"interactive"},{"name":"alpha","kind":"background"},{"name":"alpha","kind":"interactive"}]`,
	"non-object elements":  `[1,"alpha",null,["alpha","interactive"],{"name":"alpha","kind":"interactive"}]`,
	"pretty printed":       "[\n  {\n    \"name\": \"alpha\",\n    \"kind\": \"interactive\"\n  }\n]\n",
	"escaped name":         `[{"name":"\u0061lpha","kind":"interactive"}]`,
	"other element broken": `[{"name":1,"kind":"interactive"},{"name":"alpha","kind":"interactive"}]`,
}

var notRunningListings = map[string]string{
	"empty":               "",
	"white space":         " \n",
	"not json":            "alpha interactive",
	"object":              `{"name":"alpha","kind":"interactive"}`,
	"string":              `"alpha"`,
	"null":                `null`,
	"empty array":         `[]`,
	"trailing data":       `[{"name":"alpha","kind":"interactive"}] []`,
	"trailing garbage":    `[{"name":"alpha","kind":"interactive"}]x`,
	"two arrays":          `[{"name":"alpha","kind":"interactive"}][{"name":"alpha","kind":"interactive"}]`,
	"truncated":           `[{"name":"alpha","kind":"interactive"}`,
	"absent":              `[{"name":"bravo","kind":"interactive"}]`,
	"background only":     `[{"name":"alpha","kind":"background"}]`,
	"no kind":             `[{"name":"alpha"}]`,
	"split objects":       `[{"name":"alpha","kind":"background"},{"name":"bravo","kind":"interactive"}]`,
	"name case":           `[{"name":"Alpha","kind":"interactive"}]`,
	"kind case":           `[{"name":"alpha","kind":"Interactive"}]`,
	"member case":         `[{"Name":"alpha","Kind":"interactive"}]`,
	"name not string":     `[{"name":["alpha"],"kind":"interactive"}]`,
	"kind not string":     `[{"name":"alpha","kind":["interactive"]}]`,
	"nested":              `[[{"name":"alpha","kind":"interactive"}]]`,
	"name with space":     `[{"name":"alpha ","kind":"interactive"}]`,
	"member in sub-value": `[{"x":{"name":"alpha","kind":"interactive"}}]`,
}

// R-CC32-ODQU
func TestSendRunningIff(t *testing.T) {
	for label, out := range runningListings {
		t.Run("running/"+label, func(t *testing.T) {
			f, _ := runSend(t, reply{out: []byte(out)}, reply{out: []byte("SENT")})
			if len(f.calls) != 2 {
				t.Fatalf("listing %q: %d calls, want the send to follow", out, len(f.calls))
			}
		})
	}
	for label, out := range notRunningListings {
		t.Run("not running/"+label, func(t *testing.T) {
			f, _ := runSend(t, reply{out: []byte(out)})
			if len(f.calls) != 1 {
				t.Fatalf("listing %q: %d calls, want no send", out, len(f.calls))
			}
		})
	}
}

// R-CDAZ-25HJ
func TestSendNotRunning(t *testing.T) {
	for label, out := range notRunningListings {
		t.Run(label, func(t *testing.T) {
			f, err := runSend(t, reply{out: []byte(out)})
			if !errors.Is(err, wake.ErrNotRunning) {
				t.Errorf("Send = %v, want ErrNotRunning", err)
			}
			if len(f.calls) != 1 {
				t.Errorf("%d calls, want 1", len(f.calls))
			}
		})
	}
}

// R-CEIV-FX88
func TestSendListingFails(t *testing.T) {
	for _, out := range []string{"", listing, "garbage"} {
		boom := errors.New("listing failed")
		f, err := runSend(t, reply{out: []byte(out), err: boom})
		if !errors.Is(err, boom) {
			t.Errorf("stdout %q: Send = %v, want it to wrap the runner's error", out, err)
		}
		if len(f.calls) != 1 {
			t.Errorf("stdout %q: %d calls, want 1", out, len(f.calls))
		}
	}
}

// R-QQYS-JB02
func TestSendSessionCall(t *testing.T) {
	f, _ := runSend(t, reply{out: []byte(listing)}, reply{out: []byte("SENT")})
	if len(f.calls) != 2 {
		t.Fatalf("%d calls, want 2", len(f.calls))
	}
	c := f.calls[1]
	want := []string{"-p", "-n", "events", "--model", "haiku", "--no-session-persistence", "--tools", "SendMessage,ToolSearch", "--", wake.Prompt("alpha")}
	if c.dir != "/some/dir" || c.name != "claude" || !slices.Equal(c.args, want) {
		t.Fatalf("second call = %q %q %q", c.dir, c.name, c.args)
	}
}

// R-QX2A-G5PJ
func TestSendSessionDeadline(t *testing.T) {
	f, _ := runSend(t, reply{out: []byte(listing)}, reply{out: []byte("SENT")})
	if len(f.calls) != 2 {
		t.Fatalf("%d calls, want 2", len(f.calls))
	}
	if c := f.calls[1]; !deadlineWithin(c, wake.SendLimit) {
		t.Fatalf("second call deadline %v (set %v) not within SendLimit of %v", c.deadline, c.hasDeadline, c.at)
	}
}

// R-CGYO-7GPM
func TestSendNeverRetries(t *testing.T) {
	seconds := []reply{
		{out: []byte("SENT")},
		{out: []byte("FAILED")},
		{out: nil},
		{err: errors.New("session failed")},
		{out: []byte("SENT"), err: errors.New("session failed")},
	}
	for _, second := range seconds {
		f, _ := runSend(t, reply{out: []byte(listing)}, second)
		if len(f.calls) != 2 {
			t.Errorf("second reply %q/%v: %d calls, want 2", second.out, second.err, len(f.calls))
		}
	}
}

// R-CI6K-L8GB
func TestSendConfirmed(t *testing.T) {
	for _, out := range []string{"SENT", "SENT\n", "  \n SENT \n", "SENT: delivered", "SENTENCE"} {
		if _, err := runSend(t, reply{out: []byte(listing)}, reply{out: []byte(out)}); err != nil {
			t.Errorf("answer %q: Send = %v, want nil", out, err)
		}
	}
}

// R-CJEG-Z070
func TestSendNotConfirmed(t *testing.T) {
	for _, out := range []string{"", "  \n", "FAILED", "FAILED: not SENT", "sent", "Sent", "I SENT it", "S ENT"} {
		if _, err := runSend(t, reply{out: []byte(listing)}, reply{out: []byte(out)}); !errors.Is(err, wake.ErrNotConfirmed) {
			t.Errorf("answer %q: Send = %v, want ErrNotConfirmed", out, err)
		}
	}
}

// R-CKMD-CRXP
func TestSendSessionFails(t *testing.T) {
	for _, out := range []string{"SENT", "", "FAILED"} {
		boom := errors.New("session failed")
		if _, err := runSend(t, reply{out: []byte(listing)}, reply{out: []byte(out), err: boom}); !errors.Is(err, boom) {
			t.Errorf("stdout %q: Send = %v, want it to wrap the runner's error", out, err)
		}
	}
}
