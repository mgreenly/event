package queue

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

// errBodyNotJSON reports an event whose body is not valid JSON.
var errBodyNotJSON = errors.New("queue: event body is not valid JSON")

const timeLayout = "2006-01-02T15:04:05Z"

// MarshalJSON writes the event's envelope as one compact JSON object.
func (e Event) MarshalJSON() ([]byte, error) {
	b, err := e.appendEnvelope(nil)
	if err != nil {
		return nil, err
	}
	return append(b, '}'), nil
}

// MarshalJSON writes the entry's envelope and state as one compact JSON
// object.
func (e Entry) MarshalJSON() ([]byte, error) {
	b, err := e.appendEnvelope(nil)
	if err != nil {
		return nil, err
	}
	if !e.Taken {
		return append(b, `,"state":"waiting"}`...), nil
	}
	b = append(b, `,"state":"taken","taken_by":`...)
	b = appendString(b, e.TakenBy)
	b = append(b, `,"taken_at":`...)
	b = appendTime(b, e.TakenAt)
	return append(b, '}'), nil
}

// appendEnvelope appends the event's members, leaving the object open.
func (e Event) appendEnvelope(b []byte) ([]byte, error) {
	if !json.Valid([]byte(e.Body)) {
		return nil, errBodyNotJSON
	}
	b = append(b, `{"id":`...)
	b = strconv.AppendInt(b, e.ID, 10)
	b = append(b, `,"type":`...)
	b = appendString(b, e.Type)
	b = append(b, `,"source":`...)
	b = appendString(b, e.Source)
	b = append(b, `,"time":`...)
	b = appendTime(b, e.Time)
	b = append(b, `,"body":`...)
	return append(b, e.Body...), nil
}

// appendString appends s as a JSON string without HTML escaping.
func appendString(b []byte, s string) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // encoding a string cannot fail
	return append(b, bytes.TrimSuffix(buf.Bytes(), []byte("\n"))...)
}

// appendTime appends t in UTC, whole seconds, as a JSON string.
func appendTime(b []byte, t time.Time) []byte {
	b = append(b, '"')
	b = t.UTC().Truncate(time.Second).AppendFormat(b, timeLayout)
	return append(b, '"')
}
