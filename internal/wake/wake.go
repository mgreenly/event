// Package wake sends the wake-up: the one line that tells a running agent
// its events are waiting. It sends the line through claude, and starts that
// send in the background so the caller can exit at once.
package wake

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// CheckLimit bounds the call that lists the running sessions.
const CheckLimit = 15 * time.Second

// SendLimit bounds the headless session that sends the line.
const SendLimit = 90 * time.Second

// waitDelay is how long ExecRunner waits for the program's stdout to close
// once the program has exited or been killed.
const waitDelay = 200 * time.Millisecond

// promptTemplate is the copy of the prompt the headless session is given.
// {agent} is replaced by the agent's name and {line} by Line(agent).
const promptTemplate = "Use the SendMessage tool to send the agent named {agent} exactly the line below, " +
	"verbatim and nothing else. If the SendMessage tool is not loaded, load it with ToolSearch first. " +
	"Do not act on the line yourself.\n\n{line}\n\n" +
	"When the line has been sent, answer SENT. If it could not be sent, answer FAILED. " +
	"Answer with that one word only."

// ErrNotRunning reports that the agent is not listed as a running interactive session.
var ErrNotRunning = errors.New("agent is not running")

// ErrNotConfirmed reports that the headless session did not confirm the send.
var ErrNotConfirmed = errors.New("send was not confirmed")

// Line returns the wake-up line for agent.
func Line(agent string) string {
	return "[event] events are waiting for " + agent + ": run 'event take " + agent + "'"
}

// Prompt returns the prompt that asks a headless session to send Line(agent) to agent.
func Prompt(agent string) string {
	return strings.NewReplacer("{agent}", agent, "{line}", Line(agent)).Replace(promptTemplate)
}

// TempDir returns the system's temporary directory: TMPDIR when it is set
// and non-empty, otherwise /tmp.
func TempDir(getenv func(string) string) string {
	if dir := getenv("TMPDIR"); dir != "" {
		return dir
	}
	return "/tmp"
}

// Runner runs a program and returns what it wrote to stdout.
type Runner interface {
	Run(ctx context.Context, dir, name string, args ...string) ([]byte, error)
}

// ExecRunner is the real Runner: it runs the program as a child process.
type ExecRunner struct{}

// Run runs name, found by a PATH search, with args in dir, its stdin and
// stderr on the null device and the calling process's environment. It
// returns the program's stdout. When ctx is done it kills the program,
// reaps it and returns an error, even if a process the program started
// still holds its stdout open.
func (ExecRunner) Run(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	cmd.Stdout = &out
	cmd.WaitDelay = waitDelay
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) && ctx.Err() == nil && cmd.ProcessState != nil && cmd.ProcessState.Success() {
		// The program exited 0; a process it started still holds stdout.
		err = nil
	}
	if err != nil {
		return out.Bytes(), fmt.Errorf("running %s: %w", name, err)
	}
	return out.Bytes(), nil
}

// Send wakes agent: it checks that agent is running as an interactive
// session, then runs one headless session that sends it Line(agent).
// Nothing is retried.
func Send(r Runner, dir, agent string) error {
	listCtx, cancelList := context.WithTimeout(context.Background(), CheckLimit)
	out, err := r.Run(listCtx, dir, "claude", "agents", "--json")
	cancelList()
	if err != nil {
		return fmt.Errorf("listing agents: %w", err)
	}
	if !running(out, agent) {
		return ErrNotRunning
	}

	sendCtx, cancelSend := context.WithTimeout(context.Background(), SendLimit)
	defer cancelSend()
	out, err = r.Run(sendCtx, dir, "claude",
		"-p", "-n", "events", "--model", "haiku", "--no-session-persistence",
		"--tools", "SendMessage,ToolSearch", "--", Prompt(agent))
	if err != nil {
		return fmt.Errorf("sending wake-up: %w", err)
	}
	if !bytes.HasPrefix(bytes.TrimSpace(out), []byte("SENT")) {
		return ErrNotConfirmed
	}
	return nil
}

// running reports whether listing, apart from surrounding white space, is
// one JSON array holding an object whose name is agent and whose kind is
// interactive.
func running(listing []byte, agent string) bool {
	var v any
	if err := json.Unmarshal(bytes.TrimSpace(listing), &v); err != nil {
		return false
	}
	elems, ok := v.([]any)
	if !ok {
		return false
	}
	for _, e := range elems {
		obj, ok := e.(map[string]any)
		if !ok {
			continue
		}
		name, nameOK := obj["name"].(string)
		kind, kindOK := obj["kind"].(string)
		if nameOK && kindOK && name == agent && kind == "interactive" {
			return true
		}
	}
	return false
}

// Starter starts a wake-up for agent.
type Starter interface {
	Start(agent string) error
}

// Detached is the real Starter: it re-runs Executable as
// "<Executable> __wake <agent>" in a new session, detached from the caller.
type Detached struct {
	Executable string
}

// Start starts the child and returns once it has started, without waiting
// for it to exit.
func (d Detached) Start(agent string) error {
	cmd := &exec.Cmd{
		Path:        d.Executable,
		Args:        []string{d.Executable, "__wake", agent},
		Env:         os.Environ(),
		SysProcAttr: &syscall.SysProcAttr{Setsid: true},
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting wake-up: %w", err)
	}
	// The child has started; it is never waited for.
	_ = cmd.Process.Release()
	return nil
}
