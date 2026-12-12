// Command event records that something happened and hands each event to the
// agent that owns its type, exactly once.
package main

import (
	"os"
	"time"

	"github.com/mgreenly/event/internal/cli"
	"github.com/mgreenly/event/internal/wake"
)

func main() {
	// When the executable cannot be found, the wake-up's start fails, and
	// add's result does not depend on it.
	exe, _ := os.Executable()
	os.Exit(cli.Run(os.Args[1:], cli.Deps{
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Getenv:  os.Getenv,
		Now:     time.Now,
		Sleep:   time.Sleep,
		Starter: wake.Detached{Executable: exe},
		Runner:  wake.ExecRunner{},
	}))
}
