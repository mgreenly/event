package queue_test

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/mgreenly/event/internal/queue"
)

// handles opens n queues on one fresh file, each yielding when busy.
func handles(t *testing.T, n int) []*queue.Queue {
	t.Helper()
	path := dbPath(t)
	qs := make([]*queue.Queue, n)
	for i := range qs {
		qs[i] = open(t, path, yielding())
	}
	return qs
}

func TestConcurrent(t *testing.T) {
	t.Run("adds", func(t *testing.T) {
		// R-ZXLJ-HYLP
		const workers, each = 8, 10
		qs := handles(t, workers)
		results := make([][]queue.AddResult, workers)
		errs := make([]error, workers)
		var wg sync.WaitGroup
		for w := range workers {
			wg.Go(func() {
				for i := range each {
					r, err := qs[w].Add("t", fmt.Sprintf("w%d", w), "", fmt.Sprintf(`{"w":%d,"i":%d}`, w, i))
					if err != nil {
						errs[w] = err
						return
					}
					results[w] = append(results[w], r)
				}
			})
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		es := list(t, qs[0])
		if len(es) != workers*each {
			t.Fatalf("List shows %d events, want %d", len(es), workers*each)
		}
		for i, e := range es {
			if e.ID != int64(i+1) {
				t.Fatalf("ids have a gap: position %d holds %d", i, e.ID)
			}
		}
		seen := map[int64]bool{}
		for w := range workers {
			for i, r := range results[w] {
				if seen[r.Event.ID] {
					t.Errorf("id %d returned twice", r.Event.ID)
				}
				seen[r.Event.ID] = true
				e := es[r.Event.ID-1]
				if e.Source != fmt.Sprintf("w%d", w) || e.Body != fmt.Sprintf(`{"w":%d,"i":%d}`, w, i) {
					t.Errorf("id %d shows %+v", r.Event.ID, e)
				}
			}
		}
	})

	t.Run("same key", func(t *testing.T) {
		// R-ZYTF-VQCE
		const workers = 8
		qs := handles(t, workers)
		news := make([]bool, workers)
		var wg sync.WaitGroup
		for w := range workers {
			wg.Go(func() {
				r, err := qs[w].Add("t", "s", "the-key", "{}")
				if err != nil {
					t.Error(err)
				}
				news[w] = r.New
			})
		}
		wg.Wait()
		n := 0
		for _, isNew := range news {
			if isNew {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%d adds returned New, want 1", n)
		}
		if es := list(t, qs[0]); len(es) != 1 {
			t.Errorf("List shows %d events, want 1", len(es))
		}
	})

	t.Run("add and take", func(t *testing.T) {
		// R-001C-9I33
		for round := range 20 {
			qs := handles(t, 3)
			if err := qs[0].SetDefault("a"); err != nil {
				t.Fatal(err)
			}
			var (
				wg     sync.WaitGroup
				added  queue.AddResult
				first  []queue.Event
				errAdd error
				errTk  error
			)
			wg.Go(func() { added, errAdd = qs[1].Add("t", "s", "", "{}") })
			wg.Go(func() {
				errTk = qs[2].Take("a", func(e queue.Event) error { first = append(first, e); return nil })
			})
			wg.Wait()
			if errAdd != nil || errTk != nil {
				t.Fatalf("round %d: add %v, take %v", round, errAdd, errTk)
			}
			second := take(t, qs[0], "a")
			count := 0
			for _, e := range append(first, second...) {
				if e.ID == added.Event.ID {
					count++
				}
			}
			if count != 1 {
				t.Errorf("round %d: handed out %d times", round, count)
			}
			if es := list(t, qs[0]); len(es) != 1 || !es[0].Taken || es[0].TakenBy != "a" {
				t.Errorf("round %d: List %+v", round, es)
			}
		}
	})

	t.Run("takes", func(t *testing.T) {
		// R-0198-N9TS
		const takers = 6
		qs := handles(t, takers)
		q := qs[0]
		if err := q.SetRoute("ta", "alpha"); err != nil {
			t.Fatal(err)
		}
		if err := q.SetRoute("tb", "bravo"); err != nil {
			t.Fatal(err)
		}
		want := map[string]map[int64]bool{"alpha": {}, "bravo": {}}
		for i := range 60 {
			typ, agent := "ta", "alpha"
			if i%3 == 0 {
				typ, agent = "tb", "bravo"
			}
			want[agent][add(t, q, typ, "s", "", "{}").Event.ID] = true
		}
		agents := []string{"alpha", "bravo", "alpha", "bravo", "alpha", "alpha"}
		got := make([][]queue.Event, takers)
		var wg sync.WaitGroup
		for i := range takers {
			wg.Go(func() {
				if err := qs[i].Take(agents[i], func(e queue.Event) error {
					got[i] = append(got[i], e)
					return nil
				}); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		handed := map[string]map[int64]int{"alpha": {}, "bravo": {}}
		for i, events := range got {
			for j, e := range events {
				handed[agents[i]][e.ID]++
				if j > 0 && events[j-1].ID >= e.ID {
					t.Errorf("take %d out of order: %v", i, ids(events))
				}
			}
		}
		for agent, set := range want {
			if len(handed[agent]) != len(set) {
				t.Errorf("%s: handed %d distinct events, want %d", agent, len(handed[agent]), len(set))
			}
			for id, n := range handed[agent] {
				if !set[id] || n != 1 {
					t.Errorf("%s: event %d handed %d times (waiting for it: %v)", agent, id, n, set[id])
				}
			}
		}
	})
}

func TestClose(t *testing.T) {
	t.Run("operations fail after Close", func(t *testing.T) {
		// R-02H5-11KH
		q, err := queue.Open(dbPath(t), noSleep(t))
		if err != nil {
			t.Fatal(err)
		}
		if err := q.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := q.Add("t", "s", "", "{}"); err == nil {
			t.Error("Add succeeded")
		}
		if err := q.Take("a", func(queue.Event) error { return nil }); err == nil {
			t.Error("Take succeeded")
		}
		if err := q.List(func(queue.Entry) error { return nil }); err == nil {
			t.Error("List succeeded")
		}
		if err := q.SetRoute("t", "a"); err == nil {
			t.Error("SetRoute succeeded")
		}
		if err := q.RemoveRoute("t"); err == nil {
			t.Error("RemoveRoute succeeded")
		}
		if err := q.SetDefault("a"); err == nil {
			t.Error("SetDefault succeeded")
		}
		if _, err := q.Routes(); err == nil {
			t.Error("Routes succeeded")
		}
	})

	t.Run("releases the file", func(t *testing.T) {
		// R-03P1-ETB6
		path := dbPath(t)
		q, err := queue.Open(path, noSleep(t))
		if err != nil {
			t.Fatal(err)
		}
		add(t, q, "t", "s", "", "{}")
		if err := q.SetDefault("a"); err != nil {
			t.Fatal(err)
		}
		if err := q.Close(); err != nil {
			t.Fatal(err)
		}
		slept := false
		other := open(t, path, queue.Options{
			Now:   func() time.Time { return base },
			Sleep: func(time.Duration) { slept = true },
		})
		if _, err := other.Add("t", "s", "", "{}"); err != nil {
			t.Fatal(err)
		}
		if slept {
			t.Error("Add waited after the other queue closed")
		}
	})
}
