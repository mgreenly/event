package wake_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// The test binary doubles as the program the seams run. When helperMode is
// set in its environment it acts as that program instead of running tests.
const (
	helperMode    = "WAKE_TEST_HELPER"
	helperFIFO    = "WAKE_TEST_FIFO"
	helperRelease = "WAKE_TEST_RELEASE"
	helperName    = "wake-test-prog"
)

// bigSize is how many bytes the "big" helper writes to stdout.
const bigSize = 1 << 20

func TestMain(m *testing.M) {
	if mode := os.Getenv(helperMode); mode != "" {
		os.Exit(runHelper(mode))
	}
	// A helper built with -race otherwise pauses a second as it exits.
	if err := os.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0")); err != nil {
		os.Exit(2)
	}
	os.Exit(m.Run())
}

// report is what a helper saw of its own process.
type report struct {
	Args       []string
	Wd         string
	Exe        string
	Env        []string
	Pid        int
	Sid        int
	StdinNull  bool
	StdoutNull bool
	StderrNull bool
}

func observe() report {
	wd, _ := os.Getwd()
	exe, _ := os.Executable()
	sid, _, errno := syscall.RawSyscall(syscall.SYS_GETSID, 0, 0, 0)
	if errno != 0 {
		sid = 0
	}
	return report{
		Args:       os.Args[1:],
		Wd:         wd,
		Exe:        exe,
		Env:        os.Environ(),
		Pid:        os.Getpid(),
		Sid:        int(sid),
		StdinNull:  isNull(os.Stdin),
		StdoutNull: isNull(os.Stdout),
		StderrNull: isNull(os.Stderr),
	}
}

func isNull(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	null, err := os.Stat(os.DevNull)
	if err != nil {
		return false
	}
	return os.SameFile(fi, null)
}

func runHelper(mode string) int {
	switch mode {
	case "report":
		if err := json.NewEncoder(os.Stdout).Encode(observe()); err != nil {
			return 9
		}
		return 0
	case "big":
		if _, err := os.Stdout.Write(bigOutput()); err != nil {
			return 9
		}
		return 0
	case "fail":
		return 3
	case "hang":
		// Start a grandchild that inherits stdout, report both pids, block.
		exe, err := os.Executable()
		if err != nil {
			return 9
		}
		child := exec.Command(exe)
		child.Env = append(os.Environ(), helperMode+"=block")
		child.Stdout = os.Stdout
		if err := child.Start(); err != nil {
			return 9
		}
		if err := writeFIFO(os.Getenv(helperFIFO), fmt.Appendf(nil, "%d %d\n", os.Getpid(), child.Process.Pid)); err != nil {
			return 9
		}
		blockForever()
		return 9
	case "block":
		blockForever()
		return 9
	case "detached":
		data, err := json.Marshal(observe())
		if err != nil {
			return 9
		}
		if err := writeFIFO(os.Getenv(helperFIFO), data); err != nil {
			return 9
		}
		// Opening the release FIFO blocks until the test opens its other end.
		f, err := openFIFO(os.Getenv(helperRelease), os.O_RDONLY)
		if err != nil {
			return 9
		}
		_ = f.Close()
		return 0
	}
	return 9
}

// openFIFO opens the FIFO at path, a path the test made in its own
// temporary directory.
func openFIFO(path string, flag int) (*os.File, error) {
	return os.OpenFile(filepath.Clean(path), flag, 0)
}

func writeFIFO(path string, data []byte) error {
	f, err := openFIFO(path, os.O_WRONLY)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// blockForever blocks the process in a read that never completes.
func blockForever() {
	var p [2]int
	if err := syscall.Pipe(p[:]); err != nil {
		return
	}
	var b [1]byte
	for {
		if _, err := syscall.Read(p[0], b[:]); err != nil && err != syscall.EINTR {
			return
		}
	}
}

func bigOutput() []byte {
	b := make([]byte, bigSize)
	for i := range b {
		b[i] = byte('a' + i%23)
	}
	return b
}

// installHelper links the test binary into a new temporary directory under
// the made-up name helperName and returns that directory.
func installHelper(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Symlink(exe, filepath.Join(dir, helperName)); err != nil {
		t.Fatal(err)
	}
	return dir
}

func mkfifo(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func decodeReport(t *testing.T, data []byte) report {
	t.Helper()
	var r report
	if err := json.Unmarshal(bytes.TrimSpace(data), &r); err != nil {
		t.Fatalf("helper report %q: %v", data, err)
	}
	return r
}

func sameEnv(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func resolved(t *testing.T, path string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
