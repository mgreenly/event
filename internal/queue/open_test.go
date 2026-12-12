package queue_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mgreenly/event/internal/queue"
)

// withUmask runs fn with the process umask set to mask.
func withUmask(mask int, fn func()) {
	old := syscall.Umask(mask)
	defer syscall.Umask(old)
	fn()
}

func perm(t *testing.T, path string) os.FileMode {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Mode().Perm()
}

func TestOpenStorage(t *testing.T) {
	t.Run("one SQLite file the driver can use", func(t *testing.T) {
		// R-5MVY-K99N
		q, path := newQueue(t)
		add(t, q, "t", "s", "", `{"a":1}`)
		fi, err := os.Stat(path)
		if err != nil || !fi.Mode().IsRegular() {
			t.Fatalf("database is not a regular file at %s: %v", path, err)
		}
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		ctx := context.Background()
		var n int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema").Scan(&n); err != nil || n == 0 {
			t.Fatalf("read schema: %d, %v", n, err)
		}
		if _, err := db.ExecContext(ctx, "CREATE TABLE probe (x); INSERT INTO probe VALUES (1)"); err != nil {
			t.Fatalf("write: %v", err)
		}
		if err := db.QueryRowContext(ctx, "SELECT x FROM probe").Scan(&n); err != nil || n != 1 {
			t.Fatalf("read back: %d, %v", n, err)
		}
	})

	t.Run("creates missing directories 0700", func(t *testing.T) {
		// R-5O3U-Y10C
		for _, mask := range []int{0, 0o022, 0o277} {
			root := t.TempDir()
			path := filepath.Join(root, "a", "b", "c", "events.db")
			withUmask(mask, func() { open(t, path, noSleep(t)) })
			for _, d := range []string{"a", "a/b", "a/b/c"} {
				if p := perm(t, filepath.Join(root, d)); p != 0o700 {
					t.Errorf("umask %o: %s has mode %o, want 700", mask, d, p)
				}
			}
		}
	})

	t.Run("creates the file 0600", func(t *testing.T) {
		// R-5PBR-BSR1
		for _, mask := range []int{0, 0o022, 0o277} {
			path := filepath.Join(t.TempDir(), "events.db")
			withUmask(mask, func() { open(t, path, noSleep(t)) })
			if p := perm(t, path); p != 0o600 {
				t.Errorf("umask %o: database has mode %o, want 600", mask, p)
			}
		}
	})

	t.Run("keeps existing permissions", func(t *testing.T) {
		// R-5QJN-PKHQ
		root := t.TempDir()
		dir := filepath.Join(root, "event")
		other := filepath.Join(root, "other")
		path := filepath.Join(dir, "events.db")
		withUmask(0, func() {
			for _, d := range []string{dir, other} {
				if err := os.Mkdir(d, 0o750); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			// Widen the file past what Open would create.
			f, err := os.Open(filepath.Clean(path))
			if err != nil {
				t.Fatal(err)
			}
			if err := f.Chmod(0o640); err != nil {
				t.Fatal(err)
			}
			_ = f.Close()

			q := open(t, path, noSleep(t))
			add(t, q, "t", "s", "", "{}")
			open(t, filepath.Join(other, "events.db"), noSleep(t))
		})
		if p := perm(t, dir); p != 0o750 {
			t.Errorf("directory mode %o, want 750", p)
		}
		if p := perm(t, path); p != 0o640 {
			t.Errorf("file mode %o, want 640", p)
		}
		if p := perm(t, other); p != 0o750 {
			t.Errorf("existing directory mode %o, want 750", p)
		}
	})

	t.Run("files beside the database are 0600 at most", func(t *testing.T) {
		// R-5SZG-H3Z4
		for _, mask := range []int{0, 0o022} {
			dir := filepath.Join(t.TempDir(), "event")
			path := filepath.Join(dir, "events.db")
			withUmask(mask, func() {
				q := open(t, path, noSleep(t))
				add(t, q, "t", "s", "k", "{}")
				if err := q.SetDefault("a"); err != nil {
					t.Fatal(err)
				}
				take(t, q, "a")
				list(t, q)
				entries, err := os.ReadDir(dir)
				if err != nil {
					t.Fatal(err)
				}
				if len(entries) < 2 {
					t.Errorf("expected SQLite's files beside the database, found %d entries", len(entries))
				}
				for _, e := range entries {
					fi, err := e.Info()
					if err != nil {
						t.Fatal(err)
					}
					if fi.Mode().Perm()&^0o600 != 0 {
						t.Errorf("umask %o: %s has mode %o", mask, e.Name(), fi.Mode().Perm())
					}
				}
			})
		}
	})

	t.Run("new database is empty", func(t *testing.T) {
		// R-5U7C-UVPT
		q, _ := newQueue(t)
		called := 0
		if err := q.List(func(queue.Entry) error { called++; return nil }); err != nil {
			t.Fatal(err)
		}
		if called != 0 {
			t.Errorf("List called fn %d times", called)
		}
		r := routes(t, q)
		if r.Default != "" || len(r.ByType) != 0 {
			t.Errorf("Routes = %+v, want empty", r)
		}
	})
}

// record fills a queue with routes and events in both states.
func record(t *testing.T, q *queue.Queue) {
	t.Helper()
	if err := q.SetRoute("t1", "alpha"); err != nil {
		t.Fatal(err)
	}
	if err := q.SetRoute("t0", "bravo"); err != nil {
		t.Fatal(err)
	}
	if err := q.SetDefault("charlie"); err != nil {
		t.Fatal(err)
	}
	add(t, q, "t1", "s1", "k", `{"n":1}`)
	add(t, q, "t0", "s2", "", `"é<&>"`)
	take(t, q, "alpha")
	add(t, q, "t9", "s3", "", `[1,2]`)
}

func TestPersistence(t *testing.T) {
	t.Run("visible after reopening", func(t *testing.T) {
		// R-ZE35-DMQL
		path := dbPath(t)
		q1, err := queue.Open(path, noSleep(t))
		if err != nil {
			t.Fatal(err)
		}
		record(t, q1)
		wantEntries, wantRoutes := list(t, q1), routes(t, q1)
		if err := q1.Close(); err != nil {
			t.Fatal(err)
		}
		q2 := open(t, path, noSleep(t))
		sameEntries(t, list(t, q2), wantEntries)
		sameRoutes(t, routes(t, q2), wantRoutes)
	})

	t.Run("visible to another open queue", func(t *testing.T) {
		// R-ZFB1-REHA
		path := dbPath(t)
		q1 := open(t, path, noSleep(t))
		q2 := open(t, path, noSleep(t))
		record(t, q1)
		sameEntries(t, list(t, q2), list(t, q1))
		sameRoutes(t, routes(t, q2), routes(t, q1))
	})
}

func wantOpenError(t *testing.T, q *queue.Queue, err error, path string) {
	t.Helper()
	if q != nil {
		t.Errorf("Open returned a non-nil *Queue")
	}
	var oe *queue.OpenError
	if !errors.As(err, &oe) {
		t.Fatalf("Open error %v is not an *OpenError", err)
	}
	if oe.Path != path || oe.Err == nil {
		t.Errorf("OpenError = %+v, want Path %q and a cause", oe, path)
	}
}

func TestOpenFailures(t *testing.T) {
	t.Run("cannot create a directory", func(t *testing.T) {
		// R-5WN5-MF77
		root := t.TempDir()
		blocker := filepath.Join(root, "file")
		if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(blocker, "event", "events.db")
		q, err := queue.Open(path, noSleep(t))
		wantOpenError(t, q, err, path)
	})

	t.Run("cannot open the file", func(t *testing.T) {
		// R-ZGIY-567Z
		path := filepath.Join(t.TempDir(), "events.db")
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		q, err := queue.Open(path, noSleep(t))
		wantOpenError(t, q, err, path)
	})

	t.Run("leaves no database behind", func(t *testing.T) {
		// R-1UWS-9K90
		root := t.TempDir()
		blocker := filepath.Join(root, "file")
		if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		// SQLite cannot open its write-ahead log where a directory stands,
		// so Open fails after it has made the database file.
		dir := filepath.Join(root, "event")
		walBlocked := filepath.Join(dir, "events.db")
		if err := os.MkdirAll(walBlocked+"-wal", 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(walBlocked+"-wal", "keep"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{filepath.Join(blocker, "events.db"), walBlocked} {
			q, err := queue.Open(path, noSleep(t))
			wantOpenError(t, q, err, path)
			if fi, err := os.Lstat(path); err == nil {
				t.Errorf("%s exists after a failed Open (mode %v)", path, fi.Mode())
			}
		}
	})

	t.Run("not an SQLite database", func(t *testing.T) {
		// R-5Z2Y-DYOL
		for _, content := range [][]byte{
			[]byte("hello, not a database\n"),
			bytes.Repeat([]byte("plain text that is not SQLite\n"), 400),
		} {
			path := filepath.Join(t.TempDir(), "events.db")
			if err := os.WriteFile(path, content, 0o600); err != nil {
				t.Fatal(err)
			}
			q, err := queue.Open(path, noSleep(t))
			wantOpenError(t, q, err, path)
			got, err := os.ReadFile(filepath.Clean(path))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, content) {
				t.Errorf("Open changed the file's bytes")
			}
		}
	})

	t.Run("OpenError text and cause", func(t *testing.T) {
		// R-60AU-RQFA
		cause := errors.New("the cause")
		oe := &queue.OpenError{Path: "/some/where/events.db", Err: cause}
		msg := oe.Error()
		if !strings.Contains(msg, oe.Path) || !strings.Contains(msg, cause.Error()) {
			t.Errorf("Error() = %q, want it to contain %q and %q", msg, oe.Path, cause.Error())
		}
		if got := oe.Unwrap(); !errors.Is(got, cause) || errors.Unwrap(got) != nil {
			t.Errorf("Unwrap() = %v, want %v", oe.Unwrap(), cause)
		}
	})
}

func TestZeroOptions(t *testing.T) {
	// R-ZIYQ-WPPD
	q := open(t, dbPath(t), queue.Options{})
	before := time.Now().Truncate(time.Second)
	r, err := q.Add("t", "s", "", "{}")
	after := time.Now()
	if err != nil {
		t.Fatal(err)
	}
	if r.Event.Time.Before(before) || r.Event.Time.After(after) {
		t.Errorf("Time %v not within [%v, %v]", r.Event.Time, before, after)
	}
}
