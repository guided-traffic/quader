package audit

import (
	"bytes"
	"testing"
	"time"
)

// The query of a read for its window (Q-OPS-474): a range that moves with the clock stays one query within a quarter of an hour, and a
// filter, another range, another kind or another principal is another one; the rows and the timeline of the same query are one look.
func TestR_OPS_017_AReadsWindowKeysThePrincipalAndTheQuery(t *testing.T) {
	alice := Actor{Kind: "user", ID: "6c1f0a52-0d4e-4d6a-9f3e-2b8f6c1e9a01", Name: "alice"}
	at := time.Date(2026, 12, 2, 10, 1, 0, 0, time.UTC)
	last24h := func(now time.Time, filters map[string]string) Read {
		return Read{Kind: ReadRows, From: now.Add(-24 * time.Hour), To: now, Filters: filters}
	}
	base := last24h(at, nil).key(alice)
	if !bytes.Equal(base, last24h(at.Add(13*time.Minute), map[string]string{"action": ""}).key(alice)) {
		t.Fatal("the screen's refresh 13 minutes later, with an empty filter, is another query")
	}
	// The screen reads the rows and the timeline of the same filters and range when it opens: one look (follow-up of 2026-12-05).
	rows := last24h(at, map[string]string{"action": "token.*"})
	timeline := rows
	timeline.Kind = ReadTimeline
	if !bytes.Equal(rows.key(alice), timeline.key(alice)) {
		t.Fatal("the timeline of the rows' filters and range is another query")
	}
	for name, other := range map[string][]byte{
		"the next quarter of an hour": last24h(at.Add(14*time.Minute), nil).key(alice),
		"a filter":                    last24h(at, map[string]string{"action": "token.*"}).key(alice),
		"the last 7 days":             Read{Kind: ReadRows, From: at.Add(-7 * 24 * time.Hour), To: at}.key(alice),
		"the events instead of rows":  Read{Kind: ReadEvents, From: at.Add(-24 * time.Hour), To: at}.key(alice),
		"another principal":           last24h(at, nil).key(Actor{Kind: "user", ID: "0b7e8d3c-5a41-4f0e-8c2d-91e4a6f3b702", Name: "bob"}),
		"one event":                   Read{Kind: ReadEvent, ID: "01933b1e-7c2a-7f4e-9d1b-6a2f0c9e8b11"}.key(alice),
		"the timeline of 7 days":      Read{Kind: ReadTimeline, From: at.Add(-7 * 24 * time.Hour), To: at}.key(alice),
		"the timeline of a filter":    timeline.key(alice),
	} {
		if bytes.Equal(base, other) {
			t.Errorf("%s is the same query", name)
		}
	}
}
