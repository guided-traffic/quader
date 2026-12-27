package downloads

import (
	"cmp"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
)

// MaxServedContents bounds the contents a replica counts between two reports (R-BAS-140), as the usage buffer bounds its rows
// (Q-LIM-308): a download of a further content is lost and reported as lost. A content takes about 200 bytes, so the count holds at most
// about 20 MB, and the reports cut from it as much again while they wait for the main installation.
const MaxServedContents = 100_000

// servedKey is a content of a repository: the qualified name the download was addressed to and the digest of the bytes served.
type servedKey struct{ repo, sha string }

type servedEntry struct {
	n    int64
	last time.Time
}

// served is a replica's count of the downloads it served from its cache, per content (R-BAS-140, Q-BAS-561), whatever
// recordDownloads says: the main installation moves its items' download statistics by it. Every [iface.ServedEvery] the count is cut
// into reports of at most [iface.MaxServedRows] rows, each with an ID, which wait in pending until the main installation took them; no
// new cut is made while one waits, so a long outage holds at most one cut and one count. Its fields are guarded by Reporter.mu.
type served struct {
	rows     map[servedKey]*servedEntry
	lost     int64
	lostLast time.Time
	pending  []iface.ServedReport
	// due is when the next cut is made; zero makes the next flush cut.
	due time.Time
	// reported is the replica's time of the last report the main installation took, zero before the first.
	reported time.Time
}

// countLocked counts one download served from the cache; r.mu is held.
func (r *Reporter) countLocked(e iface.DownloadEvent) {
	if e.Repository == "" || e.SHA256 == "" {
		return
	}
	s := &r.served
	if s.rows == nil {
		s.rows = map[servedKey]*servedEntry{}
	}
	k := servedKey{repo: e.Repository, sha: e.SHA256}
	ent := s.rows[k]
	if ent == nil {
		if len(s.rows) >= MaxServedContents {
			r.loseLocked(1, e.At)
			return
		}
		ent = &servedEntry{}
		s.rows[k] = ent
	}
	// The count stops at the bound of a row; the time still moves, which is what the cleanup condition reads.
	ent.n = min(ent.n+1, iface.MaxServedCount)
	if e.At.After(ent.last) {
		ent.last = e.At
	}
	r.servedGaugeLocked()
}

// loseLocked notes n downloads that will not be reported, the latest at last; the next cut reports the loss.
func (r *Reporter) loseLocked(n int64, last time.Time) {
	if n <= 0 {
		return
	}
	s := &r.served
	s.lost = min(s.lost+n, iface.MaxServedCount)
	if last.After(s.lostLast) {
		s.lostLast = last
	}
	r.o.Metrics.ServedDownloads.WithLabelValues(metrics.ServedLost).Add(float64(n))
}

func (r *Reporter) servedGaugeLocked() {
	n := len(r.served.rows)
	for _, p := range r.served.pending {
		n += len(p.Rows)
	}
	r.o.Metrics.ServedContents.Set(float64(n))
}

// cutLocked moves the count into pending: reports of at most MaxServedRows rows in the order of repository and digest, each with an
// ID, the loss on the first. heartbeat makes a report without rows when there is nothing to report, which says that the replica
// reported. r.mu is held.
func (r *Reporter) cutLocked(heartbeat bool) {
	s := &r.served
	rows := make([]iface.ServedRow, 0, len(s.rows))
	for k, e := range s.rows {
		rows = append(rows, iface.ServedRow{Repository: k.repo, SHA256: k.sha, Count: e.n, Last: e.last.UTC()})
	}
	slices.SortFunc(rows, func(a, b iface.ServedRow) int {
		return cmp.Or(cmp.Compare(a.Repository, b.Repository), cmp.Compare(a.SHA256, b.SHA256))
	})
	lost, lostLast := s.lost, s.lostLast
	s.rows, s.lost, s.lostLast = nil, 0, time.Time{}
	if len(rows) == 0 && lost == 0 {
		if heartbeat {
			s.pending = append(s.pending, iface.ServedReport{Rows: []iface.ServedRow{}})
		}
		return
	}
	for i := 0; i == 0 || i < len(rows); i += iface.MaxServedRows {
		p := iface.ServedReport{ID: eventID(), Rows: rows[i:min(i+iface.MaxServedRows, len(rows))]}
		if i == 0 && lost > 0 {
			t := lostLast.UTC()
			p.Lost, p.LostLast = lost, &t
		}
		s.pending = append(s.pending, p)
	}
}

// servedParts returns the reports a flush sends: the ones that wait, or, when none waits and the time came, a new cut. None goes before
// the markers of the running replicas were read once.
func (r *Reporter) servedParts(now time.Time) []iface.ServedReport {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.o.Spool != nil && !r.looked {
		return nil // what a replica that ended lost is not known yet; a report now would end the wait for it
	}
	s := &r.served
	if len(s.pending) == 0 && !now.Before(s.due) {
		r.cutLocked(true)
		s.due = now.Add(iface.ServedEvery)
	}
	return slices.Clone(s.pending)
}

// servedSent removes the first waiting report, which the main installation took.
func (r *Reporter) servedSent(p *iface.ServedReport) {
	if p == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	s := &r.served
	if len(s.pending) > 0 {
		s.pending = s.pending[1:]
	}
	s.reported = r.now()
	r.o.Metrics.ServedReported.Set(float64(s.reported.Unix()))
	r.o.Metrics.ServedDownloads.WithLabelValues(metrics.ServedSent).Add(float64(sumServed(*p)))
	r.servedGaugeLocked()
}

// servedRefused removes the first waiting report, which the main installation refused for good: its downloads are lost, and the next
// cut says so.
func (r *Reporter) servedRefused(p *iface.ServedReport) {
	if p == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.served.pending) > 0 {
		r.served.pending = r.served.pending[1:]
	}
	n, last := lossOf(*p)
	r.loseLocked(n, last)
	r.servedGaugeLocked()
}

// servedRest returns what a drain still holds, the waiting reports and a cut of the count, and empties it.
func (r *Reporter) servedRest() []iface.ServedReport {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cutLocked(false)
	rest := r.served.pending
	r.served.pending = nil
	r.servedGaugeLocked()
	var out []iface.ServedReport
	for _, p := range rest {
		if p.ID != "" {
			out = append(out, p)
		}
	}
	return out
}

// sumServed is the downloads a report counts, its loss included.
func sumServed(p iface.ServedReport) int64 {
	var n int64
	for _, row := range p.Rows {
		n += row.Count
	}
	return n
}

// lossOf is what a report that will not be taken loses: its downloads and its loss, and the latest of them.
func lossOf(p iface.ServedReport) (int64, time.Time) {
	n := sumServed(p) + p.Lost
	var last time.Time
	for _, row := range p.Rows {
		if row.Last.After(last) {
			last = row.Last
		}
	}
	if p.LostLast != nil && p.LostLast.After(last) {
		last = *p.LostLast
	}
	return n, last
}

// LastServedReport is the replica's time of the last report of its served downloads the main installation took, zero before the
// first: the reported check servedDownloads reads it.
func (r *Reporter) LastServedReport() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.served.reported
}
