package audit

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// ReadWindow is how long a read of the trail by one principal with one query writes no second audit.read (R-OPS-017, Q-OPS-474).
// The audit log's screen reads its rows again every 30 seconds (R-UI-213, LIVE_SLOW_MS), so a page kept open for an hour makes
// 120 reads and writes four or five events (a range that moves with the clock is a new query each quarter of an hour, see key).
const ReadWindow = 15 * time.Minute

// The reads of the trail, the value of details.read.
const (
	ReadEvents   = "events"   // GET /api/v1/audit/events
	ReadRows     = "rows"     // GET /api/v1/audit/rows
	ReadEvent    = "event"    // GET /api/v1/audit/events/{id}
	ReadRow      = "row"      // GET /api/v1/audit/rows/{id}/events
	ReadTimeline = "timeline" // GET /api/v1/audit/timeline
)

// Read is one read of the trail and its query. The page (cursor, limit) is not part of it: the next page of a list is the same
// query.
type Read struct {
	// Kind is one of ReadEvents, ReadRows, ReadEvent, ReadRow and ReadTimeline.
	Kind string
	// From and To are the range as the caller gave it; zero when not given.
	From, To time.Time
	// Filters are the other filters as the caller gave them, by parameter name.
	Filters map[string]string
	// ID is the event (ReadEvent) or the row (ReadRow) read.
	ID string
}

// key is the identity of the read for its window: the principal (its kind and ID, or its name when it has none), the look (look), the
// ID, the filters, and the bounds of the range at the window's grain. A range that moves with the clock, such as the screen's last 24
// hours read again every 30 seconds, stays one query until its bounds pass into the next quarter of an hour; a range the reader
// changes by more is a new one.
func (r Read) key(a Actor) []byte {
	var b strings.Builder
	field := func(s string) {
		b.WriteString(s)
		b.WriteByte(0)
	}
	bound := func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return t.UTC().Truncate(ReadWindow).Format(time.RFC3339)
	}
	field(a.Kind)
	field(firstNonEmpty(a.ID, a.Name))
	field(r.look())
	field(strings.ToLower(r.ID))
	field(bound(r.From))
	field(bound(r.To))
	names := make([]string, 0, len(r.Filters))
	for n, v := range r.Filters {
		if v != "" {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	for _, n := range names {
		field(n)
		field(r.Filters[n])
	}
	sum := sha256.Sum256([]byte(b.String()))
	return sum[:]
}

// look is the kind of the read as its window counts it (Q-OPS-474, follow-up of 2026-12-05): the rows and the timeline of the same
// filters and range are one look, because the audit log's screen reads both at once when it opens and at each refresh, and one look
// is one entry. The read that comes first writes the event and names its own kind; the other adds nothing. Every other kind is its
// own look.
func (r Read) look() string {
	if r.Kind == ReadTimeline {
		return ReadRows
	}
	return r.Kind
}

// Details are the event's details: the kind, and the range and filters of a list or the ID of what was read, as the caller gave
// them.
func (r Read) Details() json.RawMessage {
	d := map[string]any{"read": r.Kind}
	switch r.Kind {
	case ReadEvent:
		d["event"] = r.ID
	case ReadRow:
		d["row"] = strings.ToLower(r.ID)
	default:
		filters := map[string]string{}
		for n, v := range r.Filters {
			if v != "" {
				filters[n] = v
			}
		}
		d["filters"] = filters
		if !r.From.IsZero() {
			d["from"] = r.From.UTC().Format(time.RFC3339Nano)
		}
		if !r.To.IsZero() {
			d["to"] = r.To.UTC().Format(time.RFC3339Nano)
		}
	}
	out, _ := json.Marshal(d) // strings and a map of strings always marshal
	return out
}

// ClaimRead opens the window of the read in tx and reports whether it did: true when the principal had no open window for the query,
// and the caller then writes audit.read in the same transaction. The window is a row of audit_read_mark in the database every replica
// shares, so the same query through two replicas within the window is one event; a claim also removes windows that have ended.
func ClaimRead(ctx context.Context, tx meta.Tx, a Actor, r Read) (bool, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return false, errors.New("audit: the transaction is not a PostgreSQL transaction")
	}
	qs := q.New(ptx)
	got, err := qs.ClaimAuditRead(ctx, q.ClaimAuditReadParams{Key: r.key(a), WindowSecs: ReadWindow.Seconds()})
	if err != nil {
		return false, fmt.Errorf("audit: claim a read: %w", err)
	}
	if len(got) == 0 {
		return false, nil
	}
	if _, err := qs.DeleteExpiredAuditReadMarks(ctx); err != nil {
		return false, fmt.Errorf("audit: remove ended read windows: %w", err)
	}
	return true, nil
}
