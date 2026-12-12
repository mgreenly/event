// Package queue is the event queue: one SQLite database file holding the
// events, their state, and the route table.
package queue

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"modernc.org/sqlite"
)

// BusyLimit is how long an operation waits for a busy database before it
// gives up with ErrBusy.
const BusyLimit = 10 * time.Second

// busyStep is how long an operation sleeps between tries on a busy database.
const busyStep = 20 * time.Millisecond

// schemaVersion is the user_version of a database that holds a queue.
const schemaVersion = 1

var (
	// ErrNoStateDir reports that neither XDG_STATE_HOME nor HOME locates
	// the queue.
	ErrNoStateDir = errors.New("queue: neither XDG_STATE_HOME nor HOME is set")
	// ErrBusy reports that the database stayed busy for BusyLimit.
	ErrBusy = errors.New("queue: database is busy")
	// ErrNoRoute reports that a type has no route to remove.
	ErrNoRoute = errors.New("queue: type has no route")
)

// OpenError reports that the database at Path could not be opened or
// created.
type OpenError struct {
	Path string
	Err  error
}

func (e *OpenError) Error() string {
	return fmt.Sprintf("queue: cannot open %s: %v", e.Path, e.Err)
}

// Unwrap returns the cause.
func (e *OpenError) Unwrap() error { return e.Err }

// Options carries the clock and the sleep a Queue uses. Nil fields mean
// time.Now and time.Sleep.
type Options struct {
	Now   func() time.Time
	Sleep func(time.Duration)
}

// Queue is an open queue database.
type Queue struct {
	db    *sql.DB
	now   func() time.Time
	sleep func(time.Duration)
}

// Path works out where the queue database lives from the environment.
func Path(getenv func(string) string) (string, error) {
	if x := getenv("XDG_STATE_HOME"); x != "" && filepath.IsAbs(x) {
		return filepath.Join(x, "event", "events.db"), nil
	}
	if h := getenv("HOME"); h != "" {
		return filepath.Join(h, ".local", "state", "event", "events.db"), nil
	}
	return "", ErrNoStateDir
}

const schema = `
CREATE TABLE IF NOT EXISTS events (
	id       INTEGER PRIMARY KEY,
	type     TEXT    NOT NULL,
	source   TEXT    NOT NULL,
	key      TEXT,
	time     INTEGER NOT NULL,
	body     TEXT    NOT NULL,
	taken_by TEXT,
	taken_at INTEGER,
	take_seq INTEGER
);
CREATE UNIQUE INDEX IF NOT EXISTS events_type_key ON events (type, key) WHERE key IS NOT NULL;
CREATE INDEX IF NOT EXISTS events_waiting ON events (type) WHERE taken_by IS NULL;
CREATE INDEX IF NOT EXISTS events_take ON events (take_seq, id) WHERE take_seq IS NOT NULL;
CREATE TABLE IF NOT EXISTS routes (
	type  TEXT PRIMARY KEY,
	agent TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS settings (
	name  TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
PRAGMA user_version = 1;
`

// Open opens the queue database at path, creating it and its directories
// when they are missing.
func Open(path string, opts Options) (*Queue, error) {
	q := &Queue{now: opts.Now, sleep: opts.Sleep}
	if q.now == nil {
		q.now = time.Now
	}
	if q.sleep == nil {
		q.sleep = time.Sleep
	}

	created, err := prepare(path)
	if err != nil {
		return nil, &OpenError{Path: path, Err: err}
	}

	dsn := "file:" + (&url.URL{Path: path}).EscapedPath() + "?mode=rw&_pragma=busy_timeout(0)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, q.openFailed(path, created, nil, err)
	}
	q.db = db

	err = q.retry(func() error { return q.initialize(context.Background()) })
	if errors.Is(err, ErrBusy) {
		_ = db.Close()
		return nil, fmt.Errorf("queue: %s: %w", path, err)
	}
	if err != nil {
		return nil, q.openFailed(path, created, db, err)
	}
	return q, nil
}

// openFailed releases what Open made and builds its OpenError.
func (q *Queue) openFailed(path string, created bool, db *sql.DB, err error) error {
	if db != nil {
		_ = db.Close()
	}
	if created {
		for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
			if fi, err := os.Lstat(path + suffix); err == nil && fi.Mode().IsRegular() {
				_ = os.Remove(path + suffix)
			}
		}
	}
	return &OpenError{Path: path, Err: err}
}

// prepare creates the database's missing directories with mode 0700 and
// the database file with mode 0600 when it is absent. It reports whether
// it created the file.
func prepare(path string) (bool, error) {
	if fi, err := os.Stat(path); err == nil {
		if fi.IsDir() {
			return false, fmt.Errorf("%s is a directory", path)
		}
		return false, nil
	}
	if err := makeDirs(filepath.Dir(path)); err != nil {
		return false, err
	}
	f, err := os.OpenFile(filepath.Clean(path), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return false, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = os.Remove(path)
		return false, err
	}
	return true, nil
}

// makeDirs creates dir and every missing directory above it, each with
// exactly mode 0700, leaving existing directories alone.
func makeDirs(dir string) error {
	var missing []string
	for d := dir; ; d = filepath.Dir(d) {
		fi, err := os.Stat(d)
		if err == nil {
			if !fi.IsDir() {
				return fmt.Errorf("%s is not a directory", d)
			}
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		missing = append(missing, d)
		if filepath.Dir(d) == d {
			break
		}
	}
	for i := len(missing) - 1; i >= 0; i-- {
		d := missing[i]
		if err := os.Mkdir(d, 0o700); err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return err
		}
		if err := setDirMode(d); err != nil {
			return err
		}
	}
	return nil
}

// setDirMode gives the directory it just made exactly mode 0700, whatever
// the umask took away.
func setDirMode(dir string) error {
	f, err := os.Open(filepath.Clean(dir))
	if err != nil {
		return err
	}
	if err := f.Chmod(0o700); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// initialize makes the file hold a queue when it does not yet.
func (q *Queue) initialize(ctx context.Context) error {
	c, err := q.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()

	var version int
	if err := c.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version == schemaVersion {
		return nil
	}
	if version != 0 {
		return fmt.Errorf("unknown queue version %d", version)
	}
	var mode string
	if err := c.QueryRowContext(ctx, "PRAGMA journal_mode = WAL").Scan(&mode); err != nil {
		return err
	}
	return inTx(ctx, c, func() error {
		if err := c.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
			return err
		}
		if version == schemaVersion {
			return nil
		}
		_, err := c.ExecContext(ctx, schema)
		return err
	})
}

// Close releases the database.
func (q *Queue) Close() error {
	return q.db.Close()
}

// isBusy reports whether err is SQLite finding the database locked by
// another connection.
func isBusy(err error) bool {
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return false
	}
	switch se.Code() & 0xff {
	case 5, 6: // SQLITE_BUSY, SQLITE_LOCKED
		return true
	}
	return false
}

// retry runs attempt until it does not fail busy, waiting through the
// injected Sleep, and gives up with ErrBusy once BusyLimit has elapsed by
// the injected clock.
func (q *Queue) retry(attempt func() error) error {
	start := q.now()
	for {
		err := attempt()
		if err == nil || !isBusy(err) {
			return err
		}
		if q.now().Sub(start) >= BusyLimit {
			return ErrBusy
		}
		q.sleep(busyStep)
	}
}

// inTx runs op inside BEGIN IMMEDIATE … COMMIT on c, rolling back when
// anything fails.
func inTx(ctx context.Context, c *sql.Conn, op func() error) error {
	if _, err := c.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	if err := op(); err != nil {
		_, _ = c.ExecContext(ctx, "ROLLBACK")
		return err
	}
	if _, err := c.ExecContext(ctx, "COMMIT"); err != nil {
		_, _ = c.ExecContext(ctx, "ROLLBACK")
		return err
	}
	return nil
}

// write runs op in one write transaction, retrying while the database is
// busy.
func (q *Queue) write(op func(ctx context.Context, c *sql.Conn) error) error {
	ctx := context.Background()
	return q.retry(func() error {
		c, err := q.db.Conn(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = c.Close() }()
		return inTx(ctx, c, func() error { return op(ctx, c) })
	})
}

// read runs op, retrying while the database is busy.
func (q *Queue) read(op func(ctx context.Context) error) error {
	ctx := context.Background()
	return q.retry(func() error { return op(ctx) })
}

// stamp is a clock reading as the queue records it.
func (q *Queue) stamp() time.Time {
	return q.now().UTC().Truncate(time.Second)
}
