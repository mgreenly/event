package queue_test

import (
	"errors"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mgreenly/event/internal/queue"
)

func TestList(t *testing.T) {
	t.Run("every event with its state", func(t *testing.T) {
		// R-ZTXU-CNDM
		zone := time.FixedZone("z", 9*3600)
		c := newClock(time.Date(2024, 7, 8, 9, 10, 11, 500_000_000, zone))
		c.step = 1700 * time.Millisecond
		q := open(t, dbPath(t), c.options())
		if err := q.SetRoute("t1", "alpha"); err != nil {
			t.Fatal(err)
		}
		var added []queue.Event
		for _, typ := range []string{"t1", "t2", "t1"} {
			added = append(added, add(t, q, typ, "s", "", "{}").Event)
		}
		take(t, q, "alpha")
		es := list(t, q)
		if len(es) != 3 {
			t.Fatalf("List showed %d events, want 3", len(es))
		}
		for i, e := range es {
			if !sameEvent(e.Event, added[i]) || e.Time.Location() != time.UTC {
				t.Errorf("entry %d event %+v, want %+v in UTC", i, e.Event, added[i])
			}
		}
		waiting := es[1]
		if waiting.Taken || waiting.TakenBy != "" || !waiting.TakenAt.IsZero() {
			t.Errorf("waiting entry %+v", waiting)
		}
		for _, e := range []queue.Entry{es[0], es[2]} {
			if !e.Taken || e.TakenBy != "alpha" || e.TakenAt.Location() != time.UTC ||
				e.TakenAt.Nanosecond() != 0 || e.TakenAt.IsZero() || !e.TakenAt.Equal(es[0].TakenAt) {
				t.Errorf("taken entry %+v", e)
			}
		}
		if !es[0].TakenAt.After(added[2].Time) {
			t.Errorf("TakenAt %v is not the take's time", es[0].TakenAt)
		}
	})

	t.Run("changes nothing", func(t *testing.T) {
		// R-723Q-MMET
		q, _ := routedQueue(t)
		var waiting []int64
		for _, e := range list(t, q) {
			if !e.Taken && e.Type == "t1" {
				waiting = append(waiting, e.ID)
			}
		}
		list(t, q)
		if got := take(t, q, "alpha"); !reflect.DeepEqual(ids(got), waiting) {
			t.Errorf("Take after List handed %v, want %v", ids(got), waiting)
		}
	})

	t.Run("fn error", func(t *testing.T) {
		// R-73BN-0E5I
		q, _ := routedQueue(t)
		boom := errors.New("stop")
		calls := 0
		err := q.List(func(queue.Entry) error {
			calls++
			if calls == 3 {
				return boom
			}
			return nil
		})
		if !errors.Is(err, boom) || calls != 3 {
			t.Errorf("List = %v after %d calls, want fn's error after 3", err, calls)
		}
	})
}

const (
	bigEvents = 1024
	bigBody   = 64 << 10
	heapLimit = 16 << 20
)

// bigQueue holds 1,024 events routed to "a", each with a 64 KiB body.
func bigQueue(t *testing.T) *queue.Queue {
	t.Helper()
	q, _ := newQueue(t)
	if err := q.SetDefault("a"); err != nil {
		t.Fatal(err)
	}
	body := `"` + strings.Repeat("x", bigBody-2) + `"`
	for range bigEvents {
		add(t, q, "t", "s", "", body)
	}
	return q
}

// heapAtLast returns a callback that reads HeapAlloc after a GC on the
// n-th call.
func heapAtLast(n int, heap *uint64, calls *int) func() {
	return func() {
		*calls++
		if *calls == n {
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			*heap = m.HeapAlloc
		}
	}
}

func TestStreaming(t *testing.T) {
	t.Run("Take", func(t *testing.T) {
		// R-ZV5Q-QF4B
		q := bigQueue(t)
		var heap uint64
		calls := 0
		at := heapAtLast(bigEvents, &heap, &calls)
		if err := q.Take("a", func(queue.Event) error { at(); return nil }); err != nil {
			t.Fatal(err)
		}
		if calls != bigEvents {
			t.Fatalf("fn called %d times", calls)
		}
		if heap >= heapLimit {
			t.Errorf("HeapAlloc %d on the last event, want under %d", heap, heapLimit)
		}
	})

	t.Run("List", func(t *testing.T) {
		// R-ZWDN-46V0
		q := bigQueue(t)
		var heap uint64
		calls := 0
		at := heapAtLast(bigEvents, &heap, &calls)
		if err := q.List(func(queue.Entry) error { at(); return nil }); err != nil {
			t.Fatal(err)
		}
		if calls != bigEvents {
			t.Fatalf("fn called %d times", calls)
		}
		if heap >= heapLimit {
			t.Errorf("HeapAlloc %d on the last event, want under %d", heap, heapLimit)
		}
	})
}
