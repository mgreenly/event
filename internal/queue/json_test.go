package queue_test

import (
	"testing"
	"time"

	"github.com/mgreenly/event/internal/queue"
)

var sampleTime = time.Date(2024, 2, 29, 23, 59, 59, 987_654_321, time.FixedZone("z", 3600))

func sampleEvent() queue.Event {
	return queue.Event{
		ID:     42,
		Type:   "a<b>&c",
		Source: `src "q" é`,
		Time:   sampleTime,
		Body:   `{"k":[1,2],"h":"<&>"}`,
	}
}

const sampleEnvelope = `{"id":42,"type":"a<b>&c","source":"src \"q\" é","time":"2024-02-29T22:59:59Z","body":{"k":[1,2],"h":"<&>"}`

func TestEventJSON(t *testing.T) {
	t.Run("envelope", func(t *testing.T) {
		// R-04WX-SL1V
		got, err := sampleEvent().MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if want := sampleEnvelope + `}`; string(got) != want {
			t.Errorf("MarshalJSON =\n%s\nwant\n%s", got, want)
		}
		e := sampleEvent()
		e.Body = `{ "spaced" : true }`
		got, err = e.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if want := `{"id":42,"type":"a<b>&c","source":"src \"q\" é","time":"2024-02-29T22:59:59Z","body":{ "spaced" : true }}`; string(got) != want {
			t.Errorf("body not verbatim:\n%s", got)
		}
	})

	t.Run("invalid body", func(t *testing.T) {
		// R-7P9T-W9I0
		for _, body := range []string{"", "{", "not json", `{"a":1}{"b":2}`} {
			e := sampleEvent()
			e.Body = body
			got, err := e.MarshalJSON()
			if err == nil || got != nil {
				t.Errorf("Body %q: MarshalJSON = %q, %v; want no bytes and an error", body, got, err)
			}
		}
	})
}

func TestEntryJSON(t *testing.T) {
	t.Run("state", func(t *testing.T) {
		// R-J6FF-P5Q6
		waiting := queue.Entry{Event: sampleEvent(), TakenBy: "ignored", TakenAt: sampleTime}
		got, err := waiting.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if want := sampleEnvelope + `,"state":"waiting"}`; string(got) != want {
			t.Errorf("waiting =\n%s\nwant\n%s", got, want)
		}
		taken := queue.Entry{
			Event:   sampleEvent(),
			Taken:   true,
			TakenBy: "agent <&>",
			TakenAt: time.Date(2025, 1, 2, 3, 4, 5, 999_000_000, time.FixedZone("y", -2*3600)),
		}
		got, err = taken.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if want := sampleEnvelope + `,"state":"taken","taken_by":"agent <&>","taken_at":"2025-01-02T05:04:05Z"}`; string(got) != want {
			t.Errorf("taken =\n%s\nwant\n%s", got, want)
		}
	})

	t.Run("invalid body", func(t *testing.T) {
		// R-7RPM-NSZE
		for _, taken := range []bool{false, true} {
			e := queue.Entry{Event: sampleEvent(), Taken: taken, TakenBy: "a"}
			e.Body = "{not json"
			got, err := e.MarshalJSON()
			if err == nil || got != nil {
				t.Errorf("taken %v: MarshalJSON = %q, %v; want no bytes and an error", taken, got, err)
			}
		}
	})
}
