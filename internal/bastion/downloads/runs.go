package downloads

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// The marker of a running replica (R-BAS-140, Q-BAS-30160): the count of the served downloads is in memory, so a replica that ends
// without its drain loses what it counted since its last report. It keeps a marker in the cache backend from its start until its drain
// kept the count; a replica that finds a marker nobody renews reports a loss, and the cleanup condition "not downloaded for N days"
// waits instead of judging without it.
const (
	// runRenew is how often a replica renews its marker and looks for the markers of others.
	runRenew = iface.ServedEvery
	// runEnded is how long a marker stands without a renewal before its replica counts as ended: five renewals missed, so that a cache
	// backend that fails for a moment makes no loss of a replica that runs.
	runEnded = 5 * runRenew
	// runTimeout bounds one look, so that a backend that hangs holds back the reports and the drain no longer.
	runTimeout = 30 * time.Second
)

type runKey struct{ replica, id string }

// sighting is what this replica saw of another run's marker.
type sighting struct {
	// at is the marker's last renewal by the store's clock, since the moment this replica's clock counts from: the renewal itself at
	// the first sight, the look that saw a newer one after it. A clock that is off so costs one wrong judgement, not one a minute.
	at, since time.Time
	// ended: the loss was noted; the marker is only still to be removed.
	ended bool
}

// runs is a replica's own marker and its view of the others'.
type runs struct {
	mu     sync.Mutex // one look at a time, and none beside the drain
	marked bool
	closed bool
	due    time.Time
	seen   map[runKey]sighting
}

// lookLoop looks at the markers at the start and then every [runRenew]; a look that failed is repeated after AdoptEvery.
func (r *Reporter) lookLoop(ctx context.Context) {
	t := time.NewTicker(r.o.AdoptEvery)
	defer t.Stop()
	for {
		if err := r.look(ctx); err != nil && ctx.Err() == nil {
			r.log.Warn("the markers of the running replicas could not be kept in the cache backend; until they can, the end of a replica "+
				"without its drain can go unseen", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// look renews the replica's marker and notes a loss for every marker whose replica ended without its drain. The served downloads are
// reported only after one look read the markers, so that the first report after a restart carries the loss.
func (r *Reporter) look(ctx context.Context) error {
	s := &r.runs
	s.mu.Lock()
	defer s.mu.Unlock()
	now := r.now()
	if r.o.Spool == nil || s.closed || now.Before(s.due) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	markErr := r.o.Spool.RunMark(ctx, r.o.Replica, r.run)
	s.marked = s.marked || markErr == nil
	markers, err := r.o.Spool.RunList(ctx)
	if err != nil {
		return errors.Join(markErr, fmt.Errorf("downloads: listing the markers of the running replicas: %w", err))
	}
	first := s.seen == nil
	if first {
		s.seen = map[runKey]sighting{}
	}
	listed := make(map[runKey]bool, len(markers))
	var removeErr error
	for _, m := range markers {
		if m.ID == r.run {
			continue
		}
		k := runKey{replica: m.Replica, id: m.ID}
		listed[k] = true
		// At the start of this process an earlier run under its own name has ended: a container that was started again.
		if !s.sight(k, m.At, now, first && m.Replica == r.o.Replica) {
			continue
		}
		r.noteEnded(m, now, s)
		// The marker goes once this replica's own stands: until the loss is reported, that one speaks for it.
		if markErr == nil {
			removeErr = errors.Join(removeErr, r.o.Spool.RunUnmark(ctx, m))
		}
	}
	maps.DeleteFunc(s.seen, func(k runKey, v sighting) bool { return !listed[k] && now.Sub(v.since) > time.Hour })
	r.mu.Lock()
	r.looked = true
	r.mu.Unlock()
	if err := errors.Join(markErr, removeErr); err != nil {
		return fmt.Errorf("downloads: keeping the markers of the running replicas: %w", err)
	}
	s.due = now.Add(runRenew)
	return nil
}

// sight takes in a marker as it stands now and reports whether its replica ended: it was not renewed for [runEnded], or restarted says
// that it cannot run any more.
func (s *runs) sight(k runKey, at, now time.Time, restarted bool) bool {
	v, known := s.seen[k]
	switch {
	case !known:
		v = sighting{at: at, since: at}
		if at.After(now) {
			v.since = now
		}
	case !v.at.Equal(at):
		v = sighting{at: at, since: now}
	}
	s.seen[k] = v
	return v.ended || restarted || now.Sub(v.since) > runEnded
}

// noteEnded notes the loss of a replica that ended without its drain, once. How much it lost is not known: the loss counts one
// download. Its time is now, the latest it can have served one.
func (r *Reporter) noteEnded(m cache.RunMarker, now time.Time, s *runs) {
	k := runKey{replica: m.Replica, id: m.ID}
	if s.seen[k].ended {
		return
	}
	s.seen[k] = sighting{at: m.At, since: now, ended: true}
	r.mu.Lock()
	r.loseLocked(1, now)
	r.mu.Unlock()
	r.log.Warn("a replica ended without its drain; the downloads it served from its cache since its last report are lost, and the main "+
		"installation is told so", "endedReplica", m.Replica, "lastSeen", m.At.UTC().Format(time.RFC3339))
}

// closeRun ends the marker's life with the drain: no look renews it afterwards, and it goes when the drain kept the count. Otherwise
// it stays, and the replica that finds it reports the loss.
func (r *Reporter) closeRun(ctx context.Context, kept bool) error {
	s := &r.runs
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if !s.marked || !kept {
		return nil
	}
	if err := r.o.Spool.RunUnmark(ctx, cache.RunMarker{Replica: r.o.Replica, ID: r.run}); err != nil {
		return fmt.Errorf("downloads: removing the marker of the running replica: %w", err)
	}
	return nil
}
