package queue_test

import (
	"errors"
	"testing"
	"time"

	"github.com/mgreenly/event/internal/queue"
)

// as returns v as a T; instantiated explicitly, it compiles only when v is
// assignable to T, which pins a declaration's type.
func as[T any](v T) T { return v }

func TestDeclarations(t *testing.T) {
	t.Run("BusyLimit", func(t *testing.T) {
		// R-4R6K-M7ZL
		if limit := as[time.Duration](queue.BusyLimit); limit != 10*time.Second {
			t.Errorf("BusyLimit = %v, want 10s", limit)
		}
	})

	t.Run("ErrNoStateDir", func(t *testing.T) {
		// R-4SEG-ZZQA
		if as[error](queue.ErrNoStateDir) == nil {
			t.Error("ErrNoStateDir is nil")
		}
	})

	t.Run("ErrBusy", func(t *testing.T) {
		// R-4TMD-DRGZ
		if as[error](queue.ErrBusy) == nil {
			t.Error("ErrBusy is nil")
		}
	})

	t.Run("ErrNoRoute", func(t *testing.T) {
		// R-4UU9-RJ7O
		if as[error](queue.ErrNoRoute) == nil {
			t.Error("ErrNoRoute is nil")
		}
	})

	t.Run("OpenError", func(t *testing.T) {
		// R-4W26-5AYD
		cause := errors.New("cause")
		oe := &queue.OpenError{Path: as[string]("/p"), Err: as[error](cause)}
		errorMethod := as[func(*queue.OpenError) string]((*queue.OpenError).Error)
		unwrap := as[func(*queue.OpenError) error]((*queue.OpenError).Unwrap)
		err := as[error](oe)
		if errorMethod(oe) != err.Error() || !errors.Is(unwrap(oe), cause) || oe.Path != "/p" {
			t.Errorf("OpenError does not carry its fields: %+v", oe)
		}
	})

	t.Run("Path", func(t *testing.T) {
		// R-4XA2-J2P2
		path := as[func(func(string) string) (string, error)](queue.Path)
		if _, err := path(func(string) string { return "/x" }); err != nil {
			t.Error(err)
		}
	})

	t.Run("Options", func(t *testing.T) {
		// R-4YHY-WUFR
		o := queue.Options{
			Now:   as[func() time.Time](time.Now),
			Sleep: as[func(time.Duration)](time.Sleep),
		}
		if o.Now == nil || o.Sleep == nil {
			t.Error("Options lost its fields")
		}
	})

	t.Run("Open", func(t *testing.T) {
		// R-4ZPV-AM6G
		openFn := as[func(string, queue.Options) (*queue.Queue, error)](queue.Open)
		q, err := openFn(dbPath(t), noSleep(t))
		if err != nil || q == nil {
			t.Fatalf("Open = %v, %v", q, err)
		}
		_ = q.Close()
	})

	t.Run("Close", func(t *testing.T) {
		// R-50XR-ODX5
		closeFn := as[func(*queue.Queue) error]((*queue.Queue).Close)
		q, err := queue.Open(dbPath(t), noSleep(t))
		if err != nil {
			t.Fatal(err)
		}
		if err := closeFn(q); err != nil {
			t.Errorf("Close: %v", err)
		}
	})

	t.Run("Event", func(t *testing.T) {
		// R-525O-25NU
		marshal := as[func(queue.Event) ([]byte, error)](queue.Event.MarshalJSON)
		e := queue.Event{
			ID:     as[int64](1),
			Type:   as[string]("t"),
			Source: as[string]("s"),
			Time:   as[time.Time](time.Unix(0, 0)),
			Body:   as[string]("{}"),
		}
		if _, err := marshal(e); err != nil {
			t.Errorf("MarshalJSON: %v", err)
		}
	})

	t.Run("Entry", func(t *testing.T) {
		// R-53DK-FXEJ
		marshal := as[func(queue.Entry) ([]byte, error)](queue.Entry.MarshalJSON)
		e := queue.Entry{
			Event:   queue.Event{ID: 1, Type: "t", Source: "s", Body: "{}"},
			Taken:   as[bool](true),
			TakenBy: as[string]("a"),
			TakenAt: as[time.Time](time.Unix(0, 0)),
		}
		ev, err := e.Event.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		en, err := marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		if string(en) == string(ev) {
			t.Error("Entry.MarshalJSON is the embedded Event's, not its own")
		}
		if e.ID != 1 {
			t.Error("Entry does not embed Event")
		}
	})

	t.Run("AddResult", func(t *testing.T) {
		// R-54LG-TP58
		r := queue.AddResult{Event: as[queue.Event](queue.Event{ID: 1}), New: as[bool](true), Agent: as[string]("a")}
		if r.Event.ID != 1 || !r.New || r.Agent != "a" {
			t.Errorf("AddResult lost its fields: %+v", r)
		}
	})

	t.Run("Add", func(t *testing.T) {
		// R-55TD-7GVX
		fn := as[func(*queue.Queue, string, string, string, string) (queue.AddResult, error)]((*queue.Queue).Add)
		q, _ := newQueue(t)
		if _, err := fn(q, "t", "s", "", "{}"); err != nil {
			t.Error(err)
		}
	})

	t.Run("Take", func(t *testing.T) {
		// R-5719-L8MM
		fn := as[func(*queue.Queue, string, func(queue.Event) error) error]((*queue.Queue).Take)
		q, _ := newQueue(t)
		if err := fn(q, "a", func(queue.Event) error { return nil }); err != nil {
			t.Error(err)
		}
	})

	t.Run("List", func(t *testing.T) {
		// R-5895-Z0DB
		fn := as[func(*queue.Queue, func(queue.Entry) error) error]((*queue.Queue).List)
		q, _ := newQueue(t)
		if err := fn(q, func(queue.Entry) error { return nil }); err != nil {
			t.Error(err)
		}
	})

	t.Run("Route", func(t *testing.T) {
		// R-5AOY-QJUP
		r := queue.Route{Type: as[string]("t"), Agent: as[string]("a")}
		if r.Type != "t" || r.Agent != "a" {
			t.Errorf("Route lost its fields: %+v", r)
		}
	})

	t.Run("Routes", func(t *testing.T) {
		// R-5BWV-4BLE
		r := queue.Routes{Default: as[string]("d"), ByType: as[[]queue.Route]([]queue.Route{{Type: "t", Agent: "a"}})}
		if r.Default != "d" || len(r.ByType) != 1 {
			t.Errorf("Routes lost its fields: %+v", r)
		}
	})

	t.Run("SetRoute", func(t *testing.T) {
		// R-5D4R-I3C3
		fn := as[func(*queue.Queue, string, string) error]((*queue.Queue).SetRoute)
		q, _ := newQueue(t)
		if err := fn(q, "t", "a"); err != nil {
			t.Error(err)
		}
	})

	t.Run("RemoveRoute", func(t *testing.T) {
		// R-5ECN-VV2S
		fn := as[func(*queue.Queue, string) error]((*queue.Queue).RemoveRoute)
		q, _ := newQueue(t)
		if err := q.SetRoute("t", "a"); err != nil {
			t.Fatal(err)
		}
		if err := fn(q, "t"); err != nil {
			t.Error(err)
		}
	})

	t.Run("SetDefault", func(t *testing.T) {
		// R-5FKK-9MTH
		fn := as[func(*queue.Queue, string) error]((*queue.Queue).SetDefault)
		q, _ := newQueue(t)
		if err := fn(q, "a"); err != nil {
			t.Error(err)
		}
	})

	t.Run("Routes method", func(t *testing.T) {
		// R-5GSG-NEK6
		fn := as[func(*queue.Queue) (queue.Routes, error)]((*queue.Queue).Routes)
		q, _ := newQueue(t)
		if _, err := fn(q); err != nil {
			t.Error(err)
		}
	})
}
