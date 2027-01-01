package virtual

import (
	"context"
	"crypto/sha256"
	"errors"
	"hash"
	"log/slog"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// DefaultSafetyTTL bounds the age of a merged entry whatever its own period says
// (R-ARCH-018): a missed invalidation can not outlive it.
const DefaultSafetyTTL = 2 * time.Hour

// Signals is the post-commit signal path of the cluster package; *cluster.Signals implements it.
type Signals interface {
	Subscribe(ctx context.Context, area string, h cluster.SignalHandler) (cancel func(), err error)
}

// Options configure [New].
type Options struct {
	Router  Router
	Decider Decider
	Locals  Locals
	// Remotes is the remote engine. Nil means the replica has none: a remote member is then
	// treated as one that cannot be asked, which a request answers with 502 and the explanation
	// with `offline`.
	Remotes Remotes
	// Names answers the shadowing check for a format without a package document (R-REPO-048, Q-REPO-270); nil makes the check
	// undetermined for such a format.
	Names NameServers
	// Documents names the package document of a name for the shadowing check of a configuration change (R-REPO-048,
	// Q-REPO-502): its canonical path, or "" for a format whose remote members are asked by Names; ok is false for a format with
	// neither, whose names shadow nothing. Nil leaves every remote member of such a check unchecked.
	Documents func(format, name string) (path string, ok bool)
	// Spellings names the further paths at which a remote member's upstream may hold the package document of a format whose names
	// have two spellings there (formats.DocumentSpeller, ADR-701): the shadowing check reads and probes each besides the canonical
	// path. Nil, and an answer of none, asks the canonical path alone.
	Spellings func(format, docPath string) []string
	// FixedVersions reports whether the format declares that a copy of an upstream's version hides nothing of the upstream
	// (catalog.Facts.VersionsFixed): the shadowing check of a copy then leaves its source out (Q-REPO-233980). Nil: no format does, and the
	// source is asked as every other remote.
	FixedVersions func(format string) bool
	// Caches registers the merged-metadata cache (CacheMerged); nil keeps none.
	Caches *cache.Registry
	// CacheBytes is proxy.merged_metadata_cache_bytes; 0 turns the cache off.
	CacheBytes int64
	// SafetyTTL bounds the age of a merged entry; zero is [DefaultSafetyTTL].
	SafetyTTL time.Duration
	// Signals delivers metadata_changed; nil never evicts early (the entries still validate
	// themselves).
	Signals Signals
	Metrics prometheus.Registerer
	// >>> WP2.9 exposure
	// FillRefused counts an upstream contact the endpoint's cache-fill policy
	// prevented (quader_endpoint_cache_fill_refused_total, R-EP-019): the remote
	// engine owns the family and counts the contacts it refuses itself; the virtual
	// engine counts the remote members it does not ask for an artifact. Nil counts
	// nothing.
	FillRefused func(endpoint string)
	// <<< WP2.9 exposure
	// Now overrides the clock, for tests.
	Now func() time.Time
	Log *slog.Logger
}

// Resolver is the virtual engine of one replica. It holds no request state beyond the merged
// cache (R-ARCH-032).
type Resolver struct {
	o      Options
	merged *cache.Cache[mergedKey, *mergedEntry]
	m      *metrics
	cancel func()
}

// New creates the engine and registers the merged-metadata cache.
func New(o Options) (*Resolver, error) {
	switch {
	case o.Router == nil:
		return nil, errors.New("virtual: no router")
	case o.Decider == nil:
		return nil, errors.New("virtual: no decision point")
	case o.Locals == nil:
		return nil, errors.New("virtual: no reader of local members")
	}
	if o.SafetyTTL <= 0 {
		o.SafetyTTL = DefaultSafetyTTL
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	m, err := newMetrics(o.Metrics)
	if err != nil {
		return nil, err
	}
	r := &Resolver{o: o, m: m}
	if o.Caches != nil && o.CacheBytes > 0 {
		r.merged = registerMerged(o.Caches, o)
	}
	return r, nil
}

// Start subscribes to metadata_changed. The engine is correct without it.
func (r *Resolver) Start(ctx context.Context) error {
	if r.o.Signals == nil || r.merged == nil {
		return nil
	}
	cancel, err := r.o.Signals.Subscribe(ctx, cluster.AreaMetadataChanged, r.onMetadataChanged)
	if err != nil {
		return err
	}
	r.cancel = cancel
	return nil
}

// Stop ends the subscription.
func (r *Resolver) Stop() {
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
}

// coordinate is the coordinate of the request as the decision point asks it of a member.
func coordinate(v repository.Repository, d Descriptor) authz.Coordinate {
	return authz.Coordinate{
		Repository: v.Name, Class: v.Class, Format: v.Format, Kind: d.Kind,
		Path: d.Path, Package: d.Package, Version: d.Version, Addressed: v.Name,
	}
}

// memberCoordinate is the coordinate a member is asked with: the request's, with the path as the member's own format describes it
// for a virtual repository that takes members of every format (Q-REPO-543), so that a grant on the member's package names decides
// it as at the member; and without the path where the descriptor is NameFiltered and the path is in no package, so that the
// member is decided anywhere in it (R-AUTHZ-005). ok is false for a member whose format gave no descriptor: it takes no part.
func memberCoordinate(coord authz.Coordinate, d Descriptor, m repository.Repository) (authz.Coordinate, bool) {
	md, ok := d.member(m.Format)
	if !ok {
		return coord, false
	}
	if d.Members != nil {
		coord.Format, coord.Kind, coord.Path, coord.Package, coord.Version = md.Format, md.Kind, md.Path, md.Package, md.Version
	}
	if d.NameFiltered && coord.Package == "" {
		coord.Path = ""
	}
	return coord, true
}

// Plan is R-REPO-019 steps 1 to 5 for one caller: the route, which depends on the stored
// configuration only, then the per-member read and populate check (R-AUTHZ-009 rules 2 and 3).
// It does not repeat the gate of step 1 on the virtual repository itself (rule 1) nor the rule for
// anonymous callers (rule 6): the coarse check of the request decided both before the format ran.
func (r *Resolver) Plan(ctx context.Context, c Caller, v repository.Repository, d Descriptor) (*Plan, error) {
	return r.plan(ctx, c, v, d, false)
}

// plan builds the plan; with all it decides every member of the repository, for the explanation.
func (r *Resolver) plan(ctx context.Context, c Caller, v repository.Repository, d Descriptor, all bool) (*Plan, error) {
	if v.Class != repository.Virtual {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "Resolution was asked for a repository that is not virtual.")
	}
	route, err := r.o.Router.Route(ctx, v, d.routeRequest())
	if err != nil {
		return nil, err
	}
	p := &Plan{Virtual: v, Descriptor: d, Route: route, Admitted: route.Admitted && !v.Disabled, usable: map[string]usable{}}
	candidates := route.Members
	if all {
		candidates = v.Members()
	} else if !p.Admitted {
		return p, nil
	}
	coord := coordinate(v, d)
	for _, m := range candidates {
		mc, described := memberCoordinate(coord, d, m)
		if !described {
			continue // a member of a format the replica does not know takes no part
		}
		read, fill := r.o.Decider.MemberUsableOn(ctx, c.Index, c.Subject, m.Name, mc)
		p.usable[m.Name.String()] = usable{read: read, fill: fill}
		// A member of the project upstream is named to every caller: its key is the same in every installation (R-REPO-019).
		if !read && m.Upstream == nil {
			p.Unreadable++
		}
	}
	if !p.Admitted {
		return p, nil
	}
	if !c.Subject.ExposureRules {
		// An endpoint with exposure rules names no member in an answer (R-EP-018), so its 404 names no placeholder either.
		r.waitingFor(ctx, c, p, coord)
	}
	for _, m := range route.Members {
		u := p.usable[m.Name.String()]
		if !u.read {
			continue
		}
		p.Members = append(p.Members, Member{Repo: m, ID: repoID(m), Position: len(p.Members), MayFill: u.fill && m.Class == repository.Remote})
	}
	p.Fingerprint = planFingerprint(c.Subject.Endpoint, p.Members)
	return p, nil
}

// planFingerprint is the SHA-256 over the endpoint and the ordered (member id, class, mayFill) of
// the members that took part (D-7, Q-REPO-110). The populate right is in it because it decides
// which versions of a remote member a merge may list (R-AUTHZ-008), the endpoint because it can
// switch that right off for every caller (R-EP-019).
func planFingerprint(endpoint string, members []Member) [32]byte {
	h := sha256.New()
	writeInt(h, int64(len(endpoint)))
	h.Write([]byte(endpoint))
	for _, m := range members {
		writeInt(h, m.ID)
		h.Write([]byte{classByte(m.Repo.Class), boolByte(m.MayFill)})
		// A remote member's delivery rules decide what its part of a merge holds (remote-curation.md R-CUR-003): a merge under other
		// rules is another merge. A member without rules adds nothing.
		if fp := m.Repo.Delivery().Fingerprint(); fp != "" {
			h.Write([]byte(fp))
			h.Write([]byte{'|'})
		}
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// writeInt feeds a number to a hash as text with a terminator, so that two sequences of numbers
// never hash alike.
func writeInt(h hash.Hash, n int64) {
	var b [24]byte
	h.Write(append(strconv.AppendInt(b[:0], n, 10), '|'))
}

func classByte(c repository.Class) byte {
	switch c {
	case repository.Local:
		return 'l'
	case repository.Remote:
		return 'r'
	}
	return 'v'
}

func boolByte(v bool) byte {
	if v {
		return 1
	}
	return 0
}

// KeepsAway reports whether the claims, pin rules and exclude patterns in effect in v (nil for a
// repository addressed directly) keep a search term away from a member (R-NUGET-016, R-NUGET-018
// step 2). It reads the replica's claim index and decides nothing about the caller.
func (r *Resolver) KeepsAway(ctx context.Context, v *repository.Repository, member repository.Repository, term string) (bool, error) {
	return r.o.Router.KeepsAway(ctx, v, member, term)
}

// RemoteRefused reports whether a global claim keeps a name from a remote repository addressed directly (R-REPO-023).
func (r *Resolver) RemoteRefused(ctx context.Context, remote repository.Repository, name string) (bool, error) {
	return r.o.Router.RemoteRefused(ctx, remote, name, nil)
}

// DeployTarget is the repository a write to the virtual repository goes to (R-REPO-021,
// R-AUTHZ-009 rule 5): 405 no_deploy_target when there is none, and 404 when the target is
// disabled or being deleted, like any request to it.
func (r *Resolver) DeployTarget(v repository.Repository) (repository.Repository, error) {
	return v.WriteTarget()
}

// notFound is the 404 of a resolution that found nothing. It is the same error for a package that
// does not exist and for one that only exists in members the caller cannot read (R-AUTHZ-009 rule 8).
func notFound() error { return authz.NotFound() }

// waitingFor notes the placeholder a 404 of the plan names (R-REPO-072, Q-REPO-382): the first member of the project upstream
// in list order that is not active, that the route would have kept had it been active (its patterns, the pin rules and the
// claims, Route.Placeholders), and that the caller would read by its level or a grant once it is (step 4); a user flagged
// external is not told about an internal one. The others the caller would read are counted.
func (r *Resolver) waitingFor(ctx context.Context, c Caller, p *Plan, coord authz.Coordinate) {
	for _, m := range p.Route.Placeholders {
		mc, described := memberCoordinate(coord, p.Descriptor, m)
		if !described {
			continue
		}
		if read, _ := r.o.Decider.MemberUsableOn(ctx, c.Index, c.Subject, m.Name, mc); !read {
			continue
		}
		if p.waiting == nil {
			w := m
			p.waiting = &w
			continue
		}
		p.othersWaiting++
	}
}

// NotFoundMessage is the sentence of the placeholder a 404 of the plan names (R-REPO-072), "" when there is none: for a format
// that walks the members of the plan itself (formats.VirtualPlan.NotFound).
func (p *Plan) NotFoundMessage() string {
	if p.waiting == nil || p.waiting.Upstream == nil {
		return ""
	}
	return repository.PlaceholderSentence(p.waiting.Name, p.waiting.Upstream.State, p.othersWaiting)
}

// notFound is the 404 of a resolution of the plan that found nothing (R-REPO-019 step 7): the sentence of the placeholder the
// caller would have been served from had it been active, when there is one, else the one 404 of every missing resource. The
// kind and the code are the same either way, so each format answers its own not-found code and status; only the message
// differs, and the format renders it in its error shape (R-REPO-072).
func (p *Plan) notFound() error {
	if p.waiting != nil && p.waiting.Upstream != nil {
		if e := repository.PlaceholderNotFound(p.waiting.Name, p.waiting.Upstream.State, p.othersWaiting); e != nil {
			return e
		}
	}
	return notFound()
}
