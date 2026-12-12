package wake_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mgreenly/event/internal/wake"
)

func TestDeclarations(t *testing.T) {
	// R-BL9A-9FFK
	t.Run("Line", func(t *testing.T) {
		if as[func(string) string](wake.Line)("a") == "" {
			t.Fatal("Line returned the empty string")
		}
	})

	// R-BMH6-N769
	t.Run("Prompt", func(t *testing.T) {
		if as[func(string) string](wake.Prompt)("a") == "" {
			t.Fatal("Prompt returned the empty string")
		}
	})

	// R-QJNE-8OJW
	t.Run("Runner", func(t *testing.T) {
		f := &fakeRunner{t: t, script: []reply{{out: []byte("ok")}}}
		r := as[wake.Runner](f)
		out, err := r.Run(context.Background(), "/d", "prog", "x", "y")
		if err != nil || string(out) != "ok" {
			t.Fatalf("Run through Runner = %q, %v", out, err)
		}
		if len(f.calls) != 1 || f.calls[0].name != "prog" || strings.Join(f.calls[0].args, " ") != "x y" {
			t.Fatalf("calls = %+v", f.calls)
		}
	})

	// R-QKVA-MGAL
	t.Run("ExecRunner", func(t *testing.T) {
		r := as[wake.Runner](wake.ExecRunner{})
		m := as[func(wake.ExecRunner, context.Context, string, string, ...string) ([]byte, error)](wake.ExecRunner.Run)
		absent := filepath.Join(t.TempDir(), "absent")
		if _, err := r.Run(t.Context(), t.TempDir(), absent); err == nil {
			t.Error("Run through Runner of an absent program = nil error")
		}
		if _, err := m(wake.ExecRunner{}, t.Context(), t.TempDir(), absent); err == nil {
			t.Error("ExecRunner.Run of an absent program = nil error")
		}
	})

	// R-QS6O-X2QR
	t.Run("CheckLimit", func(t *testing.T) {
		if d := as[time.Duration](wake.CheckLimit); d != 15*time.Second {
			t.Fatalf("CheckLimit = %v", d)
		}
	})

	// R-QTEL-AUHG
	t.Run("SendLimit", func(t *testing.T) {
		if d := as[time.Duration](wake.SendLimit); d != 90*time.Second {
			t.Fatalf("SendLimit = %v", d)
		}
	})

	// R-BQ4V-SIEC
	t.Run("TempDir", func(t *testing.T) {
		f := as[func(func(string) string) string](wake.TempDir)
		if f(func(string) string { return "" }) == "" {
			t.Fatal("TempDir returned the empty string")
		}
	})

	// R-BSKO-K1VQ
	t.Run("ErrNotRunning", func(t *testing.T) {
		if as[error](wake.ErrNotRunning) == nil {
			t.Fatal("ErrNotRunning is nil")
		}
	})

	// R-BTSK-XTMF
	t.Run("ErrNotConfirmed", func(t *testing.T) {
		if as[error](wake.ErrNotConfirmed) == nil {
			t.Fatal("ErrNotConfirmed is nil")
		}
		if errors.Is(wake.ErrNotConfirmed, wake.ErrNotRunning) {
			t.Error("errors.Is(ErrNotConfirmed, ErrNotRunning) is true")
		}
		if errors.Is(wake.ErrNotRunning, wake.ErrNotConfirmed) {
			t.Error("errors.Is(ErrNotRunning, ErrNotConfirmed) is true")
		}
	})

	// R-BV0H-BLD4
	t.Run("Send", func(t *testing.T) {
		send := as[func(wake.Runner, string, string) error](wake.Send)
		boom := errors.New("boom")
		f := &fakeRunner{t: t, script: []reply{{err: boom}}}
		if err := send(f, "/d", "alpha"); !errors.Is(err, boom) || len(f.calls) != 1 {
			t.Fatalf("Send = %v after %d calls", err, len(f.calls))
		}
	})

	// R-BW8D-PD3T
	t.Run("Starter", func(t *testing.T) {
		f := &fakeStarter{}
		s := as[wake.Starter](f)
		if err := s.Start("alpha"); err != nil {
			t.Fatal(err)
		}
		if strings.Join(f.agents, ",") != "alpha" {
			t.Fatalf("started %v", f.agents)
		}
	})

	// R-BXGA-34UI
	t.Run("Detached", func(t *testing.T) {
		absent := filepath.Join(t.TempDir(), "absent")
		s := as[wake.Starter](wake.Detached{Executable: absent})
		m := as[func(wake.Detached, string) error](wake.Detached.Start)
		if err := s.Start("alpha"); err == nil {
			t.Error("Start through Starter of an absent program = nil")
		}
		if err := m(wake.Detached{Executable: absent}, "alpha"); err == nil {
			t.Error("Detached.Start of an absent program = nil")
		}
	})
}

// as returns v as a T; it compiles only when v is assignable to T.
func as[T any](v T) T { return v }

type fakeStarter struct{ agents []string }

func (f *fakeStarter) Start(agent string) error {
	f.agents = append(f.agents, agent)
	return nil
}

// R-BYO6-GWL7
func TestLine(t *testing.T) {
	cases := map[string]string{
		"alpha":   "[event] events are waiting for alpha: run 'event take alpha'",
		"bravo":   "[event] events are waiting for bravo: run 'event take bravo'",
		"a b%s\n": "[event] events are waiting for a b%s\n: run 'event take a b%s\n'",
		"":        "[event] events are waiting for : run 'event take '",
	}
	for agent, want := range cases {
		if got := wake.Line(agent); got != want {
			t.Errorf("Line(%q) = %q, want %q", agent, got, want)
		}
	}
}

// R-BZW2-UOBW
func TestPromptCarriesLine(t *testing.T) {
	for _, agent := range []string{"alpha", "bravo", "", "a b", "x%sy", "{line}", "{agent}", "it's"} {
		if p := wake.Prompt(agent); !strings.Contains(p, wake.Line(agent)) {
			t.Errorf("Prompt(%q) = %q does not contain Line(%q)", agent, p, agent)
		}
	}
}

func TestTempDir(t *testing.T) {
	// R-C13Z-8G2L
	t.Run("TMPDIR set", func(t *testing.T) {
		for _, v := range []string{"/var/tmp/x", " spaced ", "relative/dir", "/"} {
			getenv := func(k string) string {
				if k == "TMPDIR" {
					return v
				}
				return ""
			}
			if got := wake.TempDir(getenv); got != v {
				t.Errorf("TempDir with TMPDIR=%q = %q", v, got)
			}
		}
	})

	// R-C2BV-M7TA
	t.Run("TMPDIR empty", func(t *testing.T) {
		t.Setenv("TMPDIR", t.TempDir())
		getenv := func(k string) string {
			if k == "TMPDIR" {
				return ""
			}
			return "other"
		}
		if got := wake.TempDir(getenv); got != "/tmp" {
			t.Errorf("TempDir = %q, want /tmp", got)
		}
	})
}
