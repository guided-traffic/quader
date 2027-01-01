package fills

import (
	"sort"
	"strings"
	"time"
)

// RunningUnit is a running download as the API answers it: the entries of one unit's key across the fresh live rows, with the finished
// rows of the same key that belong to it (R-OPS-049 "Across replicas").
type RunningUnit struct {
	Entry
	// Replica is the pod name of the replica whose part of the unit began first among those that run.
	Replica string
	// Elapsed is the time since the unit's begin at the read: the elapsed time at the write plus the age of the write.
	Elapsed time.Duration
}

// Units is a read merged into units: the running ones in the order of their begin, the finished ones newest first, at most MaxFinished,
// and the count of the running ones, those a replica left out of its row included.
type Units struct {
	Running      []RunningUnit
	Finished     []Finished
	RunningCount int
}

// member is one record of a unit's key: a running entry of a fresh live row or a finished row.
type member struct {
	running *RunningUnit
	done    *Finished
	start   time.Time
	end     time.Time
}

// Merge turns a read into units (R-OPS-049, R-OPS-052, Q-OPS-429). The records of one key are one unit: a key of a run of work (a queue
// row's run, a mirror pass's image, the database task's run) whatever lies between them; a key of a client's unit, which repeats, when the
// next record begins at most MergeGap after the end of the ones before. A unit with a running record runs; its bytes are the sum of its
// records', its total the sum where every record has one, its speed the sum of the running records'; its outcome is failed before
// interrupted before cancelled before completed. A record another one went on from ([share]) counts with what it read, and its end is not
// the unit's. A live row older than FreshIntervals intervals is left out (its replica stalled or
// stopped).
func Merge(v View, interval time.Duration) Units {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	byKey := map[string][]member{}
	var keys []string
	add := func(key string, m member) {
		if _, ok := byKey[key]; !ok {
			keys = append(keys, key)
		}
		byKey[key] = append(byKey[key], m)
	}
	out := Units{}
	fresh := FreshIntervals * interval
	for _, l := range v.Live {
		if l.Age > fresh {
			continue
		}
		out.RunningCount += l.Omitted
		for _, e := range l.Downloads {
			r := &RunningUnit{Entry: e, Replica: l.Replica, Elapsed: time.Duration(e.ElapsedMs)*time.Millisecond + l.Age}
			add(unitKey(e.Unit, e.ID), member{running: r, start: e.StartedAt, end: v.Now})
		}
	}
	for i := range v.Finished {
		f := &v.Finished[i]
		add(unitKey(f.Unit, f.ID), member{done: f, start: f.StartedAt, end: f.FinishedAt})
	}
	for _, key := range keys {
		for _, session := range sessions(key, byKey[key]) {
			if r, ok := mergeRunning(session, v.Now); ok {
				out.Running = append(out.Running, r)
				continue
			}
			out.Finished = append(out.Finished, mergeFinished(session))
		}
	}
	out.RunningCount += len(out.Running)
	sort.SliceStable(out.Running, func(i, j int) bool {
		if !out.Running[i].StartedAt.Equal(out.Running[j].StartedAt) {
			return out.Running[i].StartedAt.Before(out.Running[j].StartedAt)
		}
		return out.Running[i].ID < out.Running[j].ID
	})
	sort.SliceStable(out.Finished, func(i, j int) bool {
		if !out.Finished[i].FinishedAt.Equal(out.Finished[j].FinishedAt) {
			return out.Finished[i].FinishedAt.After(out.Finished[j].FinishedAt)
		}
		return out.Finished[i].ID > out.Finished[j].ID
	})
	if len(out.Finished) > MaxFinished {
		out.Finished = out.Finished[:MaxFinished]
	}
	return out
}

// sessions splits the records of one key into units, each in the order of its begin: a client's key ("c|…") where a record begins more
// than MergeGap after the end of the records before; every other key is one unit.
func sessions(key string, ms []member) [][]member {
	sort.SliceStable(ms, func(i, j int) bool { return ms[i].start.Before(ms[j].start) })
	if !strings.HasPrefix(key, "c|") {
		return [][]member{ms}
	}
	var out [][]member
	var cur []member
	var end time.Time
	for _, m := range ms {
		if len(cur) > 0 && m.start.Sub(end) > MergeGap {
			out = append(out, cur)
			cur = nil
		}
		if len(cur) == 0 || m.end.After(end) {
			end = m.end
		}
		cur = append(cur, m)
	}
	return append(out, cur)
}

// share is what one record of a unit adds to it.
type share struct {
	bytes, resumed int64
	total          *int64
	// superseded says that a later record went on where this one ended without completing: its outcome is not the unit's.
	superseded bool
}

// shares are what the records of a unit, in the order of their begin, add to it. A download that is cut and goes on, on this replica or
// another, leaves a record that ended without completing and a later one that begins with the staged bytes (storage.md R-STOR-118): the
// bytes the first one read count once, in it. So does the size of the files both had.
func shares(ms []member) []share {
	out := make([]share, len(ms))
	carried := false
	for i, m := range ms {
		s := &out[i]
		if m.running != nil {
			s.bytes, s.resumed, s.total = m.running.Bytes, m.running.Resumed, m.running.Total
		} else {
			s.bytes, s.resumed, s.total = m.done.Bytes, m.done.Resumed, m.done.Total
			s.superseded = m.done.Outcome != OutcomeCompleted && continued(m, ms[i+1:])
		}
		switch {
		case s.superseded && s.total != nil:
			read := s.bytes + s.resumed
			if carried {
				read = s.bytes
			}
			s.total = &read
		case carried && s.total != nil:
			rest := max(*s.total-s.resumed, 0)
			s.total = &rest
		}
		if carried {
			s.resumed = 0
		}
		carried = carried || s.superseded
	}
	return out
}

// continued says that a record after m went on with its work: a later record of the same run of work (a queue row's released run, a mirror
// pass), or one of a client's unit that began with staged bytes.
func continued(m member, later []member) bool {
	for _, l := range later {
		if l.start.Before(m.end) {
			continue
		}
		unit, resumed := "", int64(0)
		if l.running != nil {
			unit, resumed = l.running.Unit, l.running.Resumed
		} else {
			unit, resumed = l.done.Unit, l.done.Resumed
		}
		if resumed > 0 || !strings.HasPrefix(unit, "c|") {
			return true
		}
	}
	return false
}

// mergeRunning is a unit with a running record; ok is false for one whose records all ended.
func mergeRunning(ms []member, now time.Time) (RunningUnit, bool) {
	var first *RunningUnit
	for _, m := range ms {
		if m.running != nil {
			first = m.running
			break
		}
	}
	if first == nil {
		return RunningUnit{}, false
	}
	u := *first
	head := ms[0]
	u.ID, u.StartedAt = idOf(head), head.start
	if head.done != nil {
		u.Name, u.Path, u.By = head.done.Name, head.done.Path, deref(head.done.By)
	} else {
		u.Name, u.Path, u.By = head.running.Name, head.running.Path, head.running.By
	}
	u.Version, u.Bytes, u.Resumed, u.Restarted, u.Parts, u.Speed = "", 0, 0, "", 0, nil
	u.WaitsUntil = waitsUntil(ms)
	var total int64
	known := true
	parts := shares(ms)
	for i, m := range ms {
		s := parts[i]
		if s.superseded { // there when the running record took the work up
			u.Resumed += s.bytes
		} else {
			u.Bytes += s.bytes
		}
		u.Resumed += s.resumed
		if m.running != nil {
			e := m.running
			u.Parts += e.Parts
			if u.Restarted == "" {
				u.Restarted = e.Restarted
			}
			u.Elapsed = max(u.Elapsed, e.Elapsed)
			if e.Speed != nil {
				s := *e.Speed
				if u.Speed != nil {
					s += *u.Speed
				}
				u.Speed = &s
			}
			if u.Version == "" {
				u.Version = e.Version
			}
		} else {
			f := m.done
			u.Parts += f.Parts
			if u.Version == "" {
				u.Version = f.Version
			}
		}
		if s.total == nil {
			known = false
		} else {
			total += *s.total
		}
	}
	u.Total = nil
	if known {
		u.Total = &total
	}
	// A unit of several records ran since its first record's begin; one record keeps its replica's monotonic reading.
	if since := now.Sub(u.StartedAt); len(ms) > 1 && since > u.Elapsed {
		u.Elapsed = since
	}
	return u, true
}

// waitsUntil is until when a unit waits for its turn: the latest of its running records' times where every one of them waits; nil for a
// unit of which a replica reads a file.
func waitsUntil(ms []member) *time.Time {
	var until *time.Time
	for _, m := range ms {
		switch {
		case m.running == nil:
		case m.running.WaitsUntil == nil:
			return nil
		case until == nil || m.running.WaitsUntil.After(*until):
			until = m.running.WaitsUntil
		}
	}
	return until
}

// mergeFinished is a unit whose records all ended.
func mergeFinished(ms []member) Finished {
	u := *ms[0].done
	u.Version, u.Bytes, u.Resumed, u.Parts = "", 0, 0, 0
	var total int64
	known := true
	rank := map[string]int{OutcomeCompleted: 0, OutcomeCancelled: 1, OutcomeInterrupted: 2, OutcomeFailed: 3}
	u.Outcome, u.Failure = OutcomeCompleted, nil
	parts := shares(ms)
	for i, m := range ms {
		f, s := m.done, parts[i]
		u.Bytes += s.bytes
		u.Resumed += s.resumed
		u.Parts += f.Parts
		if u.Version == "" {
			u.Version = f.Version
		}
		if s.total == nil {
			known = false
		} else {
			total += *s.total
		}
		if f.FinishedAt.After(u.FinishedAt) || f.FinishedAt.Equal(u.FinishedAt) {
			u.FinishedAt, u.Replica = f.FinishedAt, f.Replica
		}
		if s.superseded {
			continue
		}
		if rank[f.Outcome] > rank[u.Outcome] || (f.Outcome == OutcomeFailed && u.Outcome == OutcomeFailed) {
			u.Outcome, u.Failure = f.Outcome, f.Failure
		}
	}
	u.Total = nil
	if known {
		u.Total = &total
	}
	if len(ms) == 1 {
		return u // one record keeps its replica's monotonic reading
	}
	u.DurationMs = max(u.FinishedAt.Sub(u.StartedAt).Milliseconds(), 0)
	for _, m := range ms {
		u.DurationMs = max(u.DurationMs, m.done.DurationMs)
	}
	return u
}

func idOf(m member) string {
	if m.done != nil {
		return m.done.ID
	}
	return m.running.ID
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
