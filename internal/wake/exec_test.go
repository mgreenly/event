package wake_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"github.com/mgreenly/event/internal/wake"
)

// usePATH points PATH at an empty directory followed by the helper's.
func usePATH(t *testing.T) string {
	t.Helper()
	dir := installHelper(t)
	t.Setenv("PATH", t.TempDir()+string(os.PathListSeparator)+dir)
	return dir
}

// pipeStdin makes the test's own stdin a pipe for the rest of the test, so
// a child that inherited it would not see the null device.
func pipeStdin(t *testing.T) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if isNull(r) {
		t.Fatal("a pipe looks like the null device")
	}
	saved := os.Stdin
	os.Stdin = r
	t.Cleanup(func() {
		os.Stdin = saved
		_ = r.Close()
		_ = w.Close()
	})
}

func runReport(t *testing.T, dir, name string, args ...string) report {
	t.Helper()
	t.Setenv(helperMode, "report")
	out, err := wake.ExecRunner{}.Run(t.Context(), dir, name, args...)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return decodeReport(t, out)
}

// R-QM37-081A
func TestExecRunnerResolvesName(t *testing.T) {
	t.Run("PATH search", func(t *testing.T) {
		helperDir := usePATH(t)
		r := runReport(t, t.TempDir(), helperName, "x")
		if resolved(t, r.Exe) != resolved(t, filepath.Join(helperDir, helperName)) {
			t.Fatalf("ran %q, want the %s on PATH", r.Exe, helperName)
		}
	})
	t.Run("name with a slash", func(t *testing.T) {
		helperDir := installHelper(t)
		t.Setenv("PATH", t.TempDir())
		path := filepath.Join(helperDir, helperName)
		r := runReport(t, t.TempDir(), path)
		if resolved(t, r.Exe) != resolved(t, path) {
			t.Fatalf("ran %q, want %q", r.Exe, path)
		}
	})
}

// R-QNB3-DZRZ
func TestExecRunnerArgs(t *testing.T) {
	usePATH(t)
	for _, args := range [][]string{
		nil,
		{"agents", "--json"},
		{"-p", "--", "two words", "", "a\nb", "--json", "'quoted'", "$HOME"},
	} {
		r := runReport(t, t.TempDir(), helperName, args...)
		if !slices.Equal(r.Args, args) {
			t.Errorf("program got %q, want %q", r.Args, args)
		}
	}
}

// R-QOIZ-RRIO
func TestExecRunnerDir(t *testing.T) {
	usePATH(t)
	dir := filepath.Join(t.TempDir(), "work")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	r := runReport(t, dir, helperName)
	if resolved(t, r.Wd) != resolved(t, dir) {
		t.Fatalf("working directory %q, want %q", r.Wd, dir)
	}
}

// R-2IUH-HGP1
func TestExecRunnerStdout(t *testing.T) {
	usePATH(t)
	t.Setenv(helperMode, "big")
	out, err := wake.ExecRunner{}.Run(t.Context(), t.TempDir(), helperName)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !bytes.Equal(out, bigOutput()) {
		t.Fatalf("got %d bytes of stdout, want the %d the program wrote", len(out), bigSize)
	}
}

// R-C4RO-DRAO
func TestExecRunnerNullStreams(t *testing.T) {
	usePATH(t)
	pipeStdin(t)
	r := runReport(t, t.TempDir(), helperName)
	if !r.StdinNull || !r.StderrNull {
		t.Fatalf("stdin null %v, stderr null %v; want both", r.StdinNull, r.StderrNull)
	}
}

// R-C5ZK-RJ1D
func TestExecRunnerEnv(t *testing.T) {
	usePATH(t)
	t.Setenv("WAKE_TEST_MARKER", "marker value")
	r := runReport(t, t.TempDir(), helperName)
	if !sameEnv(r.Env, os.Environ()) {
		t.Fatalf("program environment %q\nwant the caller's %q", r.Env, os.Environ())
	}
}

// R-C77H-5AS2
func TestExecRunnerCannotStart(t *testing.T) {
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	notExec := filepath.Join(empty, "not-executable")
	if err := os.WriteFile(notExec, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"wake-test-absent", filepath.Join(empty, "absent"), notExec} {
		if _, err := (wake.ExecRunner{}).Run(t.Context(), t.TempDir(), name); err == nil {
			t.Errorf("Run(%q) = nil error", name)
		}
	}
}

// R-C8FD-J2IR
func TestExecRunnerNonZeroExit(t *testing.T) {
	usePATH(t)
	t.Setenv(helperMode, "fail")
	if _, err := (wake.ExecRunner{}).Run(t.Context(), t.TempDir(), helperName); err == nil {
		t.Fatal("Run = nil error for a program that exited 3")
	}
}

// R-66SB-7SVY
func TestExecRunnerKillsOnDone(t *testing.T) {
	usePATH(t)
	fifo := mkfifo(t, "pids")
	t.Setenv(helperMode, "hang")
	t.Setenv(helperFIFO, fifo)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := wake.ExecRunner{}.Run(ctx, t.TempDir(), helperName)
		done <- err
	}()

	f, err := openFIFO(fifo, os.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(f)
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	var pid, gpid int
	if _, err := fmt.Sscan(string(data), &pid, &gpid); err != nil {
		t.Fatalf("helper report %q: %v", data, err)
	}
	t.Cleanup(func() { _ = syscall.Kill(gpid, syscall.SIGKILL) })

	cancel()
	if err := <-done; err == nil {
		t.Fatal("Run = nil error after ctx was cancelled")
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("signal 0 to the program = %v, want ESRCH: not killed and reaped", err)
	}
	if err := syscall.Kill(gpid, 0); err != nil {
		t.Fatalf("grandchild gone (%v): the test did not prove a held stdout", err)
	}
}

// startDetached starts the helper through Detached and returns what it
// reported; the helper then waits on the release FIFO.
func startDetached(t *testing.T, agent string) (report, string) {
	t.Helper()
	exe := filepath.Join(installHelper(t), helperName)
	reportFIFO := mkfifo(t, "report")
	release := mkfifo(t, "release")
	t.Setenv(helperMode, "detached")
	t.Setenv(helperFIFO, reportFIFO)
	t.Setenv(helperRelease, release)
	t.Cleanup(func() {
		f, err := openFIFO(release, os.O_WRONLY|syscall.O_NONBLOCK)
		if err == nil {
			_ = f.Close()
		}
	})

	// A Start that waited for the child would block here for ever: the
	// child cannot finish until the report below is read.
	if err := (wake.Detached{Executable: exe}).Start(agent); err != nil {
		t.Fatalf("Start = %v", err)
	}

	f, err := openFIFO(reportFIFO, os.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(f)
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	r := decodeReport(t, data)

	rel, err := openFIFO(release, os.O_WRONLY)
	if err != nil {
		t.Fatal(err)
	}
	_ = rel.Close()
	var ws syscall.WaitStatus
	if _, err := syscall.Wait4(r.Pid, &ws, 0, nil); err != nil {
		t.Fatalf("reaping the child: %v", err)
	}
	return r, exe
}

// R-CLU9-QJOE
func TestDetachedArgs(t *testing.T) {
	r, exe := startDetached(t, "alpha beta")
	if resolved(t, r.Exe) != resolved(t, exe) {
		t.Errorf("child ran %q, want %q", r.Exe, exe)
	}
	if !slices.Equal(r.Args, []string{"__wake", "alpha beta"}) {
		t.Errorf("child arguments %q, want [__wake \"alpha beta\"]", r.Args)
	}
}

// R-CN26-4BF3
func TestDetachedNewSession(t *testing.T) {
	r, _ := startDetached(t, "alpha")
	if r.Sid != r.Pid {
		t.Fatalf("child session id %d, want its pid %d", r.Sid, r.Pid)
	}
}

// R-COA2-I35S
func TestDetachedNullStreams(t *testing.T) {
	pipeStdin(t)
	r, _ := startDetached(t, "alpha")
	if !r.StdinNull || !r.StdoutNull || !r.StderrNull {
		t.Fatalf("null stdin %v, stdout %v, stderr %v; want all", r.StdinNull, r.StdoutNull, r.StderrNull)
	}
}

// R-CPHY-VUWH
func TestDetachedEnv(t *testing.T) {
	t.Setenv("WAKE_TEST_MARKER", "detached marker")
	r, _ := startDetached(t, "alpha")
	if !sameEnv(r.Env, os.Environ()) {
		t.Fatalf("child environment %q\nwant the caller's %q", r.Env, os.Environ())
	}
}

// R-CQPV-9MN6
func TestDetachedDoesNotWait(t *testing.T) {
	// startDetached calls Start before the child can finish, checks that it
	// returned nil, and only then lets the child exit.
	r, _ := startDetached(t, "alpha")
	if r.Pid == 0 {
		t.Fatal("child did not report")
	}
}

// R-CT5O-164K
func TestDetachedCannotStart(t *testing.T) {
	dir := t.TempDir()
	notExec := filepath.Join(dir, "not-executable")
	if err := os.WriteFile(notExec, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, exe := range []string{filepath.Join(dir, "absent"), notExec, dir} {
		if err := (wake.Detached{Executable: exe}).Start("alpha"); err == nil {
			t.Errorf("Start with Executable %q = nil", exe)
		}
	}
}
