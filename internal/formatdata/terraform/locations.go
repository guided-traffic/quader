package terraform

import (
	"context"
	"sync"
	"time"
)

const (
	// locationKept is how long a module's location stays in the replica's memory at most: from the gate that read it to the end of its fetch.
	locationKept = time.Minute
	// maxLocations bounds the locations held at once, each at most 4 KiB (maxLocationLength of the format).
	maxLocations = 1024
)

type locationKey struct {
	repoID    int64
	name, ver string
}

// heldLocation is a location, the timer of its time and what takes its watch of the download's context back.
type heldLocation struct {
	location string
	timer    *time.Timer
	unwatch  func() bool
}

// locations are the locations of module versions with their credentials, each held for the one fetch that follows (Q-TF-108). They live in
// the replica's memory alone.
type locations struct {
	mu   sync.Mutex
	held map[locationKey]*heldLocation
}

// hold keeps a location until ctx ends, for at most the time given, in place of an earlier one of the version. It reports false when the
// memory is full: the location is not kept then.
func (l *locations) hold(ctx context.Context, k locationKey, location string, kept time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.held[k]; !ok && len(l.held) >= maxLocations {
		return false
	}
	if l.held == nil {
		l.held = map[locationKey]*heldLocation{}
	}
	h := &heldLocation{location: location}
	drop := func() { l.drop(k, h) }
	h.timer, h.unwatch = time.AfterFunc(kept, drop), context.AfterFunc(ctx, drop)
	l.held[k] = h
	return true
}

// drop forgets h; a later location of the version stays.
func (l *locations) drop(k locationKey, h *heldLocation) {
	l.mu.Lock()
	defer l.mu.Unlock()
	h.timer.Stop()
	h.unwatch()
	if l.held[k] == h {
		delete(l.held, k)
	}
}

func (l *locations) get(k locationKey) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	h, ok := l.held[k]
	if !ok {
		return "", false
	}
	return h.location, true
}

// HoldLocation implements the remote part of the port (Q-TF-108).
func (s *Store) HoldLocation(ctx context.Context, repoID int64, name, ver, location string) bool {
	return s.locations.hold(ctx, locationKey{repoID, name, ver}, location, locationKept)
}

// HeldLocation implements the remote part of the port (Q-TF-108).
func (s *Store) HeldLocation(repoID int64, name, ver string) (string, bool) {
	return s.locations.get(locationKey{repoID, name, ver})
}
