package conan

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The manifest of a file that is passed through (R-CONAN-018, repositories-and-proxy.md R-REPO-044): a remote with cache.storeArtifacts
// false stores no manifest, so the request for a file carries its revision's with it, from the gate to the check of the file.
//
//	GET conan_package.tgz ─▶ withManifests: an empty holder in the request's context
//	                      ─▶ BeforeArtifact: conanmanifest.txt from the engine, held to the revision ─▶ the holder
//	                      ─▶ InspectFill: the file ↔ the holder's manifest, which is then let go
//	                      ─▶ the request ends: the holder lets go of what is left
//
// Without a manifest in the holder or the store the check refuses the file (manifestOf).

// maxPendingManifests is how many manifests a replica holds at once for files it passes through, each of at most manifest.MaxBytes as
// sent. It does not follow the remote engine's max_concurrent_fetches.
const maxPendingManifests = 256

// remoteShare is the part of the places that one remote holds at most, so that its requests, which hold a place also while they wait for a
// fetch slot, leave room for the other remotes: a quarter, as of the fetch slots (Q-REPO-496) and of the work memory
// ([workmem.ChargeFor]).
const remoteShare = 4

// pendingManifests counts the manifests the replica holds for files it passes through, all of them and each remote's.
type pendingManifests struct {
	mu    sync.Mutex
	held  int64
	of    map[int64]int64 // by the remote's ID; no entry for one that holds none
	limit int64
	// maxBytes is the longest manifest that is taken.
	maxBytes int64
}

func newPendingManifests() *pendingManifests {
	return &pendingManifests{of: map[int64]int64{}, limit: maxPendingManifests, maxBytes: manifest.MaxBytes}
}

// take counts one manifest more of the remote repo, or refuses it at its share or at the bound; give gives its place back.
func (p *pendingManifests) take(repo int64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.held >= p.limit || p.of[repo] >= max(p.limit/remoteShare, 1) {
		return errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica passes as many Conan files through as it checks at once; retry.",
			errs.WithRetryAfter(time.Second))
	}
	p.held++
	p.of[repo]++
	return nil
}

func (p *pendingManifests) give(repo int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.held--
	if p.of[repo]--; p.of[repo] == 0 {
		delete(p.of, repo)
	}
}

// smallestPart is the last part a manifest's charge is made in: what most manifests hold with their parse.
const smallestPart = 256 << 10

// manifestCharge is what one pending manifest is charged to the replica's work memory, in the remote's name. Before the fetch it is the
// longest manifest, in parts that fall to a quarter each, the largest first, so that a request which waits for room holds little. fit then
// gives back the parts the manifest does not need, which no lack of room can refuse.
type manifestCharge struct {
	holder string
	total  int64
	parts  []chargedPart
}

type chargedPart struct {
	n       int64
	release func()
}

func (c *manifestCharge) add(ctx context.Context, n int64) error {
	release, err := workmem.ChargeFor(ctx, c.holder, n)
	if err != nil {
		return err
	}
	c.parts, c.total = append(c.parts, chargedPart{n, release}), c.total+n
	return nil
}

// reserve charges n bytes. What was charged before a refusal is the caller's to release.
func (c *manifestCharge) reserve(ctx context.Context, n int64) error {
	for ; n > smallestPart; n /= 4 {
		if err := c.add(ctx, n-n/4); err != nil {
			return err
		}
	}
	return c.add(ctx, n)
}

// fit brings the charge to n bytes or a little more.
func (c *manifestCharge) fit(ctx context.Context, n int64) error {
	for len(c.parts) > 1 && c.total-c.parts[0].n >= n {
		c.parts[0].release()
		c.total -= c.parts[0].n
		c.parts = c.parts[1:]
	}
	if n > c.total {
		return c.add(ctx, n-c.total)
	}
	return nil
}

func (c *manifestCharge) release() {
	for _, p := range c.parts {
		p.release()
	}
	c.parts, c.total = nil, 0
}

// manifestKey names a manifest: the remote it came through and its path there. A virtual repository's request may ask several members.
type manifestKey struct {
	repo int64
	path string
}

// requestManifests holds the manifests one request fetched for the files it passes through.
type requestManifests struct {
	pending *pendingManifests
	mu      sync.Mutex
	ended   bool
	held    map[manifestKey]heldManifest
}

// heldManifest is a manifest as the upstream sent it, held to its revision by the engine's check of it; release gives its charge and its
// place back.
type heldManifest struct {
	data    []byte
	release func()
}

type requestManifestsKey struct{}

// withManifests returns ctx with an empty holder for the manifests of one request, and what lets go of everything still in it.
func (f *Format) withManifests(ctx context.Context) (context.Context, func()) {
	m := &requestManifests{pending: f.passing, held: map[manifestKey]heldManifest{}}
	return context.WithValue(ctx, requestManifestsKey{}, m), m.end
}

func manifestsOf(ctx context.Context) *requestManifests {
	m, _ := ctx.Value(requestManifestsKey{}).(*requestManifests)
	return m
}

// fetchPassed fetches the manifest at p for a file the remote passes through and puts it into the request's holder. Its place on the
// replica is taken and the longest manifest is charged to the replica's work memory before the upstream is asked; once it is here the
// charge is what the manifest and its parse hold. A request without a holder is answered by no file, so it only learns whether the upstream
// lists the revision.
func fetchPassed(ctx context.Context, h formats.Host, rq *formats.Request, l location, p formats.Path) (err error) {
	m, key := manifestsOf(ctx), manifestKey{repo: rq.Repo.NumericID(), path: p.Path}
	if m == nil {
		return listedUpstream(ctx, h, rq, l)
	}
	if m.has(key) {
		return nil
	}
	if err := m.pending.take(key.repo); err != nil {
		return err
	}
	charge := &manifestCharge{holder: "conan-passed:" + strconv.FormatInt(key.repo, 10)}
	release := sync.OnceFunc(func() {
		charge.release()
		m.pending.give(key.repo)
	})
	defer func() {
		if err != nil {
			release()
		}
	}()
	if err := charge.reserve(ctx, m.pending.maxBytes); err != nil {
		return err
	}
	data, err := h.Remote().FetchOwn(ctx, rq, p, formats.Digests{}, m.pending.maxBytes)
	if err != nil {
		return manifestUnread(l, err)
	}
	if err := charge.fit(ctx, manifest.Cost(int64(len(data)))); err != nil {
		return err
	}
	m.put(key, heldManifest{data: data, release: release})
	return nil
}

// only lets go of every manifest but the one under key: a request asks the members of a virtual repository in turn, and a member that did
// not have the file needs its manifest no longer. A nil holder has none.
func (m *requestManifests) only(key manifestKey) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, v := range m.held {
		if k != key {
			v.release()
			delete(m.held, k)
		}
	}
}

func (m *requestManifests) has(key manifestKey) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.held[key]
	return ok
}

// put holds a manifest until its file was checked or the request ends; one that comes after the request's end is let go at once.
func (m *requestManifests) put(key manifestKey, v heldManifest) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.held[key]; ok {
		old.release()
	}
	if m.ended {
		v.release()
		return
	}
	m.held[key] = v
}

// take returns the manifest under key for the one check that reads it, which releases it. A nil holder has none.
func (m *requestManifests) take(key manifestKey) (heldManifest, bool) {
	if m == nil {
		return heldManifest{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.held[key]
	delete(m.held, key)
	return v, ok
}

func (m *requestManifests) end() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ended = true
	for key, v := range m.held {
		v.release()
		delete(m.held, key)
	}
}
