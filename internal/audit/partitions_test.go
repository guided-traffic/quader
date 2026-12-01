package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// monthSink is audit_event with one partition per calendar month (UTC), as the migration builds it: a row whose month has no
// partition is refused with errNoPartition, and keepPartitions is Store.KeepPartitions, with the database's clock being the
// writer's.
type monthSink struct {
	mu         sync.Mutex
	clk        *clock
	months     map[string]bool
	rows       []row
	checks     int
	maintained int
}

func month(t time.Time) string { return t.UTC().Format("200601") }

func firstOfMonth(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// newMonthSink is a table whose maintenance last ran at maintainedAt: the partitions of that month and the next three exist.
func newMonthSink(clk *clock, maintainedAt time.Time) *monthSink {
	s := &monthSink{clk: clk, months: map[string]bool{}}
	s.maintainAt(maintainedAt)
	return s
}

// maintainAt is audit_maintain_partitions() at now.
func (s *monthSink) maintainAt(now time.Time) {
	for k := range 4 {
		s.months[month(firstOfMonth(now).AddDate(0, k, 0))] = true
	}
}

func (s *monthSink) write(_ context.Context, rows []row) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range rows {
		at, err := time.Parse(time.RFC3339Nano, r.At)
		if err != nil {
			return err
		}
		if !s.months[month(at)] {
			return errNoPartition
		}
	}
	s.rows = append(s.rows, rows...)
	return nil
}

func (s *monthSink) keepPartitions(context.Context) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checks++
	now := s.clk.now()
	if s.months[month(now)] && s.months[month(firstOfMonth(now).AddDate(0, 1, 0))] {
		return false, nil
	}
	s.maintainAt(now)
	s.maintained++
	return true, nil
}

func (s *monthSink) storedMonths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.rows))
	for i, r := range s.rows {
		at, _ := time.Parse(time.RFC3339Nano, r.At)
		out[i] = month(at)
	}
	return out
}

func (s *monthSink) counts() (checks, maintained int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.checks, s.maintained
}

// monthWriter is a writer on s whose own messages land in the returned buffer. With checkLater the periodic check is not due
// for a day, so what a test sees is the writer's answer to a missing partition alone.
func monthWriter(t *testing.T, s *monthSink, checkLater bool) (*Writer, *countMetrics, *lockedWriter) {
	t.Helper()
	m, app := &countMetrics{}, &lockedWriter{w: &bytes.Buffer{}}
	w := newWriter(Options{Replica: "r1", Config: baseCfg(), Metrics: m, Now: s.clk.now, AppLog: slog.New(slog.NewJSONHandler(app, nil))}, s)
	w.isData = func(err error) bool { return errors.Is(err, errData) }
	w.isNoPartition = func(err error) bool { return errors.Is(err, errNoPartition) }
	if checkLater {
		w.partitionsDue = s.clk.now().Add(24 * time.Hour)
	}
	return w, m, app
}

func (l *lockedWriter) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.String()
}

func hitAt(w *Writer, n int) {
	w.Record(context.Background(), Event{
		Type: "wtest.denied", Actor: Actor{Kind: "user", Name: "ann"}, Outcome: Denied,
		Details: json.RawMessage(`{"n":` + string(rune('0'+n)) + `}`),
	})
}

// monthTurns are the instants the tests below cross: the last millisecond of a month and the first of the next, at the end of a
// 30-day month, at the turn of a year and at the end of a leap February.
var monthTurns = []struct {
	name        string
	next        time.Time
	last, first string
}{
	{"a month of 30 days", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), "202611", "202612"},
	{"the turn of a year", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), "202612", "202701"},
	{"a leap February", time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC), "202802", "202803"},
}

// TestR_OPS_015_EventsAtTheLastSecondOfAMonthAndTheFirstOfTheNextAreStored: an installation made in the last second of a
// month (its migration created this month and the next three) stores the event of that second and the event of the next
// month's first instant, each in its own month, without creating anything. Unit tier, milliseconds; two rows per case.
func TestR_OPS_015_EventsAtTheLastSecondOfAMonthAndTheFirstOfTheNextAreStored(t *testing.T) {
	for _, c := range monthTurns {
		t.Run(c.name, func(t *testing.T) {
			clk := &clock{t: c.next.Add(-time.Millisecond)}
			s := newMonthSink(clk, clk.now())
			w, m, _ := monthWriter(t, s, true)
			w.Start()
			hitAt(w, 1)
			clk.add(time.Millisecond)
			hitAt(w, 2)
			flush(t, w)
			if got := s.storedMonths(); !slices.Equal(got, []string{c.last, c.first}) || m.dropped.Load() != 0 {
				t.Fatalf("stored in %v, dropped %d; want %s and %s, none dropped", got, m.dropped.Load(), c.last, c.first)
			}
			if _, maintained := s.counts(); maintained != 0 {
				t.Errorf("the partitions were created %d times; the installation had them", maintained)
			}
		})
	}
}

// TestR_OPS_015_AWriterWhoseMaintenanceDidNotRunForMonthsStillStoresEveryEvent: the partitions were last made four months
// before (the audit-retention task switched off, no replica restarted), so the next month has none. The event of the first
// instant meets the missing partition; the writer creates the partitions and stores it instead of dropping it, and says so
// in its log. Unit tier, milliseconds; two rows per case.
func TestR_OPS_015_AWriterWhoseMaintenanceDidNotRunForMonthsStillStoresEveryEvent(t *testing.T) {
	for _, c := range monthTurns {
		t.Run(c.name, func(t *testing.T) {
			clk := &clock{t: c.next.Add(-time.Millisecond)}
			s := newMonthSink(clk, c.next.AddDate(0, -4, 0))
			w, m, app := monthWriter(t, s, true)
			w.Start()
			hitAt(w, 1)
			clk.add(time.Millisecond)
			hitAt(w, 2)
			flush(t, w)
			if got := s.storedMonths(); !slices.Equal(got, []string{c.last, c.first}) || m.dropped.Load() != 0 {
				t.Fatalf("stored in %v, dropped %d; want %s and %s, none dropped", got, m.dropped.Load(), c.last, c.first)
			}
			if _, maintained := s.counts(); maintained != 1 {
				t.Errorf("the partitions were created %d times, want once", maintained)
			}
			if !strings.Contains(app.String(), "audit-retention") {
				t.Errorf("the writer did not say that it created the partitions:\n%s", app.String())
			}
		})
	}
}

// TestR_OPS_015_AWriterKeepsThePartitionsAheadWithoutAnEventOrTheScheduler: a writer that writes nothing still makes sure, on
// its first tick, that the next month has its partition, so a transactional insert in the next month's first instant finds
// it; an insert that met a missing partition makes it check again at once. Unit tier, about 1 s (one tick of the writer).
func TestR_OPS_015_AWriterKeepsThePartitionsAheadWithoutAnEventOrTheScheduler(t *testing.T) {
	next := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	clk := &clock{t: next.Add(-time.Second)}
	s := newMonthSink(clk, next.AddDate(0, -4, 0))
	w, _, _ := monthWriter(t, s, false)
	w.Start()
	waitFor(t, "the first check of the partitions", func() bool { _, n := s.counts(); return n == 1 })
	s.mu.Lock()
	ok := s.months["202701"]
	s.mu.Unlock()
	if !ok {
		t.Fatal("the next month has no partition after the check")
	}
	checks, _ := s.counts()
	w.checkPartitionsNow()
	waitFor(t, "the check an insert asked for", func() bool { n, _ := s.counts(); return n > checks })
	flush(t, w)
}

// TestR_OPS_015_AnEventNoPartitionCanTakeIsDroppedNotRetriedForEver: an event whose time lies years before every partition (a
// clock far off) still has none after the writer created the partitions; it is dropped like any event the table refuses, and
// the writer goes on. Unit tier, milliseconds.
func TestR_OPS_015_AnEventNoPartitionCanTakeIsDroppedNotRetriedForEver(t *testing.T) {
	clk := &clock{t: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	s := newMonthSink(clk, clk.now())
	w, m, _ := monthWriter(t, s, true)
	w.Start()
	w.Record(context.Background(), Event{
		Type: "wtest.denied", Actor: Actor{Kind: "user", Name: "ann"}, Outcome: Denied,
		At: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	hitAt(w, 1)
	flush(t, w)
	if got := s.storedMonths(); !slices.Equal(got, []string{"202612"}) || m.dropped.Load() != 1 {
		t.Fatalf("stored in %v, dropped %d; want the current event stored and the one of 2020 dropped", got, m.dropped.Load())
	}
}
