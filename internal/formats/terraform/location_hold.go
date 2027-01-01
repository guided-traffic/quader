package terraform

import (
	"context"
	"sync"
)

// heldLocationsKey is the context key of the locations an archive request read again from the upstream (Q-TF-108).
type heldLocationsKey struct{}

// heldLocations are the full locations, credential included, that one archive request read again from the upstream: the gate
// (moduleBeforeArtifact) writes the location it read, and the upstream request of the same request's fetch (moduleSourceRequest)
// reads it. They live on the request's context, so they end with the request and never reach another request, the store or a log.
// stored are the stored locations without a credential the gate read, which the request compares after the location refused its fetch
// (movedLocation).
type heldLocations struct {
	mu     sync.Mutex
	loc    map[string]string
	stored map[string]string
}

// withHeldLocations gives a request the place for the locations it reads again (the archive handler, Q-TF-108).
func withHeldLocations(ctx context.Context) context.Context {
	return context.WithValue(ctx, heldLocationsKey{}, &heldLocations{loc: map[string]string{}, stored: map[string]string{}})
}

// holdLocation keeps a version's full location for the rest of the request; nothing when the request has no place for it.
func holdLocation(ctx context.Context, pkg, ver, loc string) {
	if h, ok := ctx.Value(heldLocationsKey{}).(*heldLocations); ok {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.loc[pkg+"\x00"+ver] = loc
	}
}

// heldLocation is the full location the request read again for a version.
func heldLocation(ctx context.Context, pkg, ver string) (string, bool) {
	h, ok := ctx.Value(heldLocationsKey{}).(*heldLocations)
	if !ok {
		return "", false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	loc, found := h.loc[pkg+"\x00"+ver]
	return loc, found
}

// noteStoredLocation keeps the stored location the request's gate read for a version; nothing when the request has no place for it.
func noteStoredLocation(ctx context.Context, pkg, ver, loc string) {
	if h, ok := ctx.Value(heldLocationsKey{}).(*heldLocations); ok {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.stored[pkg+"\x00"+ver] = loc
	}
}

// hasPlace reports whether the request has a place for the locations it reads again: a client's archive request has, a fill no such request
// makes (the download queue, a mirror, a sync) has none, and its locations are held by the data port for a moment (RemoteStore.HoldLocation).
func hasPlace(ctx context.Context) bool {
	_, ok := ctx.Value(heldLocationsKey{}).(*heldLocations)
	return ok
}

// notedLocation is the stored location the request's gate read for a version; ok is false when it read none, or one whose credential it
// asked the upstream for again.
func notedLocation(ctx context.Context, pkg, ver string) (string, bool) {
	h, ok := ctx.Value(heldLocationsKey{}).(*heldLocations)
	if !ok {
		return "", false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	loc, found := h.stored[pkg+"\x00"+ver]
	return loc, found
}
