package report

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/vuln"
)

// AnonymousVersionsTTL is how long the cache vuln_anonymous_version_report keeps an answer (Q-VULN-302). The advisory epoch and the
// configuration revision are in the key and flush the cache when they move, so this time bounds only what neither carries: a write of
// findings (an evaluation, an image scan's detection, a triage), a manifest's scan state, a scanner's presence and the states that age
// with the clock. A visitor's version page reads again every 3 seconds while a check runs (R-UI-213), so a change reaches it within
// about 13 seconds.
const AnonymousVersionsTTL = 10 * time.Second

// AnonymousVersionsMaxBytes bounds the cache by the size of its answers: an answer of an image with the report's 1,000 findings and
// their components is one to two megabytes per holder, a package's a few kilobytes, so the bound keeps a dozen of the largest or
// thousands of the usual, whatever a crawler asks for. An answer larger than the bound is computed and not kept.
const AnonymousVersionsMaxBytes = 32 << 20

// anonymousAreas are the change areas whose applied epochs key the cache and whose changes flush it: the advisory epoch (vuln_data)
// and the configuration revision (repo_config, the repositories' settings, levels and members; claims, the namespace claims that
// make a name internal).
func anonymousAreas() []string {
	return []string{cluster.AreaVulnData, cluster.AreaRepoConfig, cluster.AreaClaims}
}

// anonymousVersions is the cache vuln_anonymous_version_report (vuln.CacheAnonymousVersionReport, Q-VULN-302): the answer of
// [Service.Version] for a caller without a credential, per replica. Every anonymous caller who reads the same holders of a version is
// told the same, so the answer is computed once per key and time, and concurrent callers of a key that is not kept join one computation.
// The answers it hands out are shared: no caller changes them.
type anonymousVersions struct {
	c      *cache.Cache[string, []RepositoryVersion]
	epochs cache.Epochs

	mu      sync.Mutex
	flights map[string]*versionFlight
}

// versionFlight is one computation of a key that concurrent callers wait for.
type versionFlight struct {
	done    chan struct{}
	val     []RepositoryVersion
	err     error
	// waiters counts the callers that joined it.
	waiters int
}

func newAnonymousVersions(reg *cache.Registry, epochs cache.Epochs) (*anonymousVersions, error) {
	if reg == nil || epochs == nil {
		return nil, errors.New("vuln report: the anonymous answer cache needs a cache registry and the change epochs")
	}
	c := cache.Register(reg, vuln.CacheAnonymousVersionReport, cache.Options[string, []RepositoryVersion]{
		MaxBytes: AnonymousVersionsMaxBytes, Weigh: weighVersions, SafetyTTL: AnonymousVersionsTTL, Areas: anonymousAreas(),
	})
	return &anonymousVersions{c: c, epochs: epochs, flights: map[string]*versionFlight{}}, nil
}

// revision is the advisory epoch and the configuration revision as the replica has applied them, read before the snapshot so that an
// answer computed on an older snapshot is never kept under a newer revision.
func (a *anonymousVersions) revision() string {
	var b strings.Builder
	for i, area := range anonymousAreas() {
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteString(strconv.FormatInt(a.epochs.Applied(area), 10))
	}
	return b.String()
}

// anonymousKey is the key of an anonymous caller's version report: the revision of the snapshot, the version, and the repositories
// that hold it in the caller's scope with how the caller reads each (whole, or the version alone). The endpoint's exposure rules, the
// distribution of the Bastion a request came through and the levels act on the answer only through that scope, so two anonymous
// callers with the same holders are told the same, and a caller whose door admits another holder gets an entry of its own.
func anonymousKey(sc Scope, format, name, version string) (string, bool) {
	var ids []int64
	for _, h := range sc.Holders {
		if h.Version == version && !slices.Contains(ids, h.RepoID) {
			ids = append(ids, h.RepoID)
		}
	}
	if len(ids) == 0 {
		return "", false
	}
	slices.Sort(ids)
	var b strings.Builder
	b.WriteString(sc.snap.revision)
	for _, part := range []string{format, name, version} {
		b.WriteByte(0x1f)
		b.WriteString(part)
	}
	for _, id := range ids {
		b.WriteByte(0x1f)
		b.WriteString(strconv.FormatInt(id, 10))
		if slices.Contains(sc.Whole, id) {
			b.WriteByte('w')
		}
	}
	return b.String(), true
}

// load returns the answer kept under key, joins the computation of it that runs, or computes it and keeps it under the fill rule of
// R-ARCH-018. A caller that joined a computation which failed (its first caller may have gone) computes on its own.
func (a *anonymousVersions) load(ctx context.Context, key string, compute func(context.Context) ([]RepositoryVersion, error)) ([]RepositoryVersion, error) {
	if v, ok := a.c.Get(key); ok {
		return v, nil
	}
	a.mu.Lock()
	if f, ok := a.flights[key]; ok {
		f.waiters++
		a.mu.Unlock()
		select {
		case <-f.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if f.err == nil {
			return f.val, nil
		}
		return compute(ctx)
	}
	// A computation that ends without an answer (a panic the server recovers) leaves its callers the error, never an empty answer, and
	// never a flight that later callers would wait on.
	f := &versionFlight{done: make(chan struct{}), err: errAbandoned}
	a.flights[key] = f
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.flights, key)
		a.mu.Unlock()
		close(f.done)
	}()
	f.val, f.err = a.c.Load(ctx, key, compute)
	return f.val, f.err
}

// errAbandoned is the result of a computation that ended without one.
var errAbandoned = errors.New("vuln report: the computation of the version report ended without an answer")

// The fixed part of each value of an answer, for weighVersions, which adds the bytes of its texts.
const (
	repositoryVersionBytes = 512
	findingBytes           = 640
	imageBytes             = 320
)

// weighVersions estimates the bytes of a kept answer for the cache's bound.
func weighVersions(key string, v []RepositoryVersion) int64 {
	n := int64(len(key))
	for _, rv := range v {
		n += repositoryVersionBytes + int64(len(rv.Repository))
		for _, f := range rv.Findings {
			n += findingBytes + int64(len(f.ID)+len(f.Repository)+len(f.Format)+len(f.Ecosystem)+len(f.Package)+len(f.Version)+len(f.Advisory)+
				len(f.Summary)+len(f.CVSSVector)+len(f.Comment)+len(f.KeyTxt)+len(f.Components))
			for _, s := range f.Aliases {
				n += int64(len(s)) + 16
			}
			for _, s := range f.FixedVersions {
				n += int64(len(s)) + 16
			}
		}
		for _, m := range rv.Images {
			n += imageBytes + int64(len(m.Digest)+len(m.Platform)+len(m.OSFamily)+len(m.OSName)+len(m.Database.Digest)+len(m.ToolVersion))
		}
	}
	return n
}
