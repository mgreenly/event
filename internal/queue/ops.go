package queue

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Event is one recorded event.
type Event struct {
	ID     int64
	Type   string
	Source string
	Time   time.Time
	Body   string
}

// Entry is an event with its state, as List shows it.
type Entry struct {
	Event
	Taken   bool
	TakenBy string
	TakenAt time.Time
}

// AddResult reports what Add recorded.
type AddResult struct {
	Event Event
	New   bool
	Agent string
}

// Route sends a type to an agent.
type Route struct {
	Type, Agent string
}

// Routes is the route table.
type Routes struct {
	Default string
	ByType  []Route
}

const defaultName = "default"

// routedTo selects the waiting events whose type routes to the agent bound
// as ?1.
const routedTo = `taken_by IS NULL AND (
	EXISTS (SELECT 1 FROM routes r WHERE r.type = events.type AND r.agent = ?1)
	OR (NOT EXISTS (SELECT 1 FROM routes r WHERE r.type = events.type)
		AND EXISTS (SELECT 1 FROM settings s WHERE s.name = 'default' AND s.value = ?1)))`

const eventColumns = `id, type, source, time, body, taken_by, taken_at`

// Add records an event unless key repeats one already used for typ.
func (q *Queue) Add(typ, source, key, body string) (AddResult, error) {
	var result AddResult
	err := q.write(func(ctx context.Context, c *sql.Conn) error {
		result = AddResult{}
		var keyArg any
		if key != "" {
			keyArg = key
			var one int
			err := c.QueryRowContext(ctx,
				`SELECT 1 FROM events WHERE type = ? AND key = ?`, typ, key).Scan(&one)
			if err == nil {
				return nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		t := q.stamp()
		res, err := c.ExecContext(ctx,
			`INSERT INTO events (type, source, key, time, body) VALUES (?, ?, ?, ?, ?)`,
			typ, source, keyArg, t.Unix(), body)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		agent, err := agentFor(ctx, c, typ)
		if err != nil {
			return err
		}
		result = AddResult{
			Event: Event{ID: id, Type: typ, Source: source, Time: t, Body: body},
			New:   true,
			Agent: agent,
		}
		return nil
	})
	if err != nil {
		return AddResult{}, fmt.Errorf("queue: add: %w", err)
	}
	return result, nil
}

// agentFor looks up the agent typ routes to now.
func agentFor(ctx context.Context, c *sql.Conn, typ string) (string, error) {
	var agent string
	err := c.QueryRowContext(ctx, `SELECT agent FROM routes WHERE type = ?`, typ).Scan(&agent)
	if err == nil {
		return agent, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	err = c.QueryRowContext(ctx, `SELECT value FROM settings WHERE name = ?`, defaultName).Scan(&agent)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return agent, err
}

// Take marks every waiting event routed to agent as taken, then hands them
// to fn one at a time in id order.
func (q *Queue) Take(agent string, fn func(Event) error) error {
	var waiting bool
	err := q.read(func(ctx context.Context) error {
		var one int
		err := q.db.QueryRowContext(ctx,
			`SELECT 1 FROM events WHERE `+routedTo+` LIMIT 1`, agent).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			waiting = false
			return nil
		}
		waiting = err == nil
		return err
	})
	if err != nil {
		return fmt.Errorf("queue: take: %w", err)
	}
	if !waiting {
		return nil
	}

	var seq, marked int64
	err = q.write(func(ctx context.Context, c *sql.Conn) error {
		marked = 0
		if err := c.QueryRowContext(ctx,
			`SELECT COALESCE(MAX(take_seq), 0) + 1 FROM events`).Scan(&seq); err != nil {
			return err
		}
		at := q.stamp()
		res, err := c.ExecContext(ctx,
			`UPDATE events SET taken_by = ?1, taken_at = ?2, take_seq = ?3 WHERE `+routedTo,
			agent, at.Unix(), seq)
		if err != nil {
			return err
		}
		marked, err = res.RowsAffected()
		return err
	})
	if err != nil {
		return fmt.Errorf("queue: take: %w", err)
	}
	if marked == 0 {
		return nil
	}
	return q.each(`SELECT `+eventColumns+` FROM events WHERE take_seq = ?1 AND id > ?2 ORDER BY id LIMIT 1`,
		seq, func(e Entry) error { return fn(e.Event) }, "take")
}

// List hands every event to fn one at a time in id order.
func (q *Queue) List(fn func(Entry) error) error {
	return q.each(`SELECT `+eventColumns+` FROM events WHERE ?1 IS NULL AND id > ?2 ORDER BY id LIMIT 1`,
		nil, fn, "list")
}

// each reads the events query selects one at a time, after the id of the
// one before, and hands each to fn. No transaction is held while fn runs.
func (q *Queue) each(query string, arg any, fn func(Entry) error, op string) error {
	var last int64
	for {
		var (
			e     Entry
			found bool
		)
		err := q.read(func(ctx context.Context) error {
			var (
				t       int64
				takenBy sql.NullString
				takenAt sql.NullInt64
			)
			err := q.db.QueryRowContext(ctx, query, arg, last).Scan(
				&e.ID, &e.Type, &e.Source, &t, &e.Body, &takenBy, &takenAt)
			if errors.Is(err, sql.ErrNoRows) {
				found = false
				return nil
			}
			if err != nil {
				return err
			}
			found = true
			e.Time = time.Unix(t, 0).UTC()
			e.Taken = takenBy.Valid
			e.TakenBy = takenBy.String
			if takenAt.Valid {
				e.TakenAt = time.Unix(takenAt.Int64, 0).UTC()
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("queue: %s: %w", op, err)
		}
		if !found {
			return nil
		}
		if err := fn(e); err != nil {
			return fmt.Errorf("queue: %s: %w", op, err)
		}
		last = e.ID
	}
}

// SetRoute makes typ route to agent.
func (q *Queue) SetRoute(typ, agent string) error {
	err := q.write(func(ctx context.Context, c *sql.Conn) error {
		_, err := c.ExecContext(ctx,
			`INSERT INTO routes (type, agent) VALUES (?1, ?2)
			 ON CONFLICT (type) DO UPDATE SET agent = ?2`, typ, agent)
		return err
	})
	if err != nil {
		return fmt.Errorf("queue: set route: %w", err)
	}
	return nil
}

// RemoveRoute deletes typ's route.
func (q *Queue) RemoveRoute(typ string) error {
	err := q.write(func(ctx context.Context, c *sql.Conn) error {
		res, err := c.ExecContext(ctx, `DELETE FROM routes WHERE type = ?`, typ)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNoRoute
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("queue: remove route %q: %w", typ, err)
	}
	return nil
}

// SetDefault makes agent the default for every type without a route. An
// empty agent clears the default.
func (q *Queue) SetDefault(agent string) error {
	err := q.write(func(ctx context.Context, c *sql.Conn) error {
		if agent == "" {
			_, err := c.ExecContext(ctx, `DELETE FROM settings WHERE name = ?`, defaultName)
			return err
		}
		_, err := c.ExecContext(ctx,
			`INSERT INTO settings (name, value) VALUES (?1, ?2)
			 ON CONFLICT (name) DO UPDATE SET value = ?2`, defaultName, agent)
		return err
	})
	if err != nil {
		return fmt.Errorf("queue: set default: %w", err)
	}
	return nil
}

// Routes returns the route table, routes sorted by type.
func (q *Queue) Routes() (Routes, error) {
	var r Routes
	err := q.read(func(ctx context.Context) error {
		r = Routes{ByType: []Route{}}
		err := q.db.QueryRowContext(ctx,
			`SELECT value FROM settings WHERE name = ?`, defaultName).Scan(&r.Default)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		rows, err := q.db.QueryContext(ctx, `SELECT type, agent FROM routes ORDER BY type`)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var rt Route
			if err := rows.Scan(&rt.Type, &rt.Agent); err != nil {
				return err
			}
			r.ByType = append(r.ByType, rt)
		}
		return rows.Err()
	})
	if err != nil {
		return Routes{}, fmt.Errorf("queue: routes: %w", err)
	}
	return r, nil
}
