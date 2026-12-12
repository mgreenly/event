package queue_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mgreenly/event/internal/queue"
)

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestPath(t *testing.T) {
	t.Run("XDG_STATE_HOME absolute", func(t *testing.T) {
		// R-5I0D-16AV
		for _, home := range []string{"", "/home/someone"} {
			got, err := queue.Path(env(map[string]string{"XDG_STATE_HOME": "/x/state", "HOME": home}))
			want := filepath.Join("/x/state", "event", "events.db")
			if got != want || err != nil {
				t.Errorf("HOME=%q: Path = %q, %v; want %q, nil", home, got, err, want)
			}
		}
	})

	t.Run("HOME fallback", func(t *testing.T) {
		// R-5J89-EY1K
		for _, xdg := range []string{"", "relative/state"} {
			got, err := queue.Path(env(map[string]string{"XDG_STATE_HOME": xdg, "HOME": "/home/someone"}))
			want := filepath.Join("/home/someone", ".local", "state", "event", "events.db")
			if got != want || err != nil {
				t.Errorf("XDG_STATE_HOME=%q: Path = %q, %v; want %q, nil", xdg, got, err, want)
			}
		}
	})

	t.Run("no state dir", func(t *testing.T) {
		// R-5KG5-SPS9
		for _, xdg := range []string{"", "relative/state"} {
			got, err := queue.Path(env(map[string]string{"XDG_STATE_HOME": xdg}))
			if got != "" || !errors.Is(err, queue.ErrNoStateDir) {
				t.Errorf("XDG_STATE_HOME=%q: Path = %q, %v; want \"\", ErrNoStateDir", xdg, got, err)
			}
		}
	})

	t.Run("touches nothing", func(t *testing.T) {
		// R-5LO2-6HIY
		dir := t.TempDir()
		before, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, vars := range []map[string]string{
			{"XDG_STATE_HOME": dir},
			{"HOME": dir},
		} {
			if _, err := queue.Path(env(vars)); err != nil {
				t.Fatal(err)
			}
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Errorf("Path created %d entries in %s", len(entries), dir)
		}
		after, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if !after.ModTime().Equal(before.ModTime()) || after.Mode() != before.Mode() {
			t.Errorf("Path changed %s", dir)
		}
	})
}
