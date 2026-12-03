package virtual

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/repository"
)

// Cache-Status values of a virtual response (R-REPO-047).
const (
	statusPartial = "quader; detail=partial"
	statusMiss    = "quader; fwd=miss"
)

// Metadata answers a metadata request of the virtual repository (R-REPO-019 step 6, R-REPO-020):
// the documents of the members the caller may use, merged by the format under the per-version
// source rule and cached per replica.
//
// A cached merge is used only when it is still valid for this caller: the key holds the members that
// took part and their populate rights (D-7), and every request that finds an entry compares the
// rev_seq of every eligible local member with the recorded ones in one query, so a local publish is
// visible on every replica as soon as its commit has returned, with or without a notification
// (R-ARCH-015). A merge that left a remote member out because it could not be asked is partial and
// never cached.
func (r *Resolver) Metadata(ctx context.Context, c Caller, p *Plan, m Merger) (_ *Merged, err error) {
	defer func() { err = c.asAddressed(p, err) }()
	repo, d := p.Virtual.Name, p.Descriptor
	if !p.Admitted {
		r.m.resolved(repo.String(), sourceNone)
		return nil, notFound()
	}
	if m.Strategy(d) == FirstMatch {
		return r.firstMatch(ctx, c, p, m)
	}
	ttl := r.mergedTTL(p.Virtual)
	var key mergedKey
	// A path that belongs to no package has no rev_seq to validate an entry with.
	cacheable := r.merged != nil && d.Package != "" && ttl > 0
	if cacheable {
		key = newMergedKey(p, c.Subject.Endpoint)
		if e, ok := r.merged.Get(key); ok {
			valid, err := r.valid(ctx, e, p)
			if err != nil {
				return nil, err
			}
			if valid {
				r.m.resolved(repo.String(), sourceCache)
				return e.result(r.o.Now(), true), nil
			}
			r.merged.Remove(key)
		}
	}
	build := func(ctx context.Context) (*mergedEntry, error) { return r.build(ctx, c, p, m, ttl) }
	var e *mergedEntry
	if cacheable {
		e, err = r.merged.Load(ctx, key, build)
	} else {
		e, err = build(ctx)
	}
	if err != nil {
		r.m.resolved(repo.String(), sourceNone)
		return nil, err
	}
	r.m.resolved(repo.String(), e.source)
	return e.result(r.o.Now(), false), nil
}

// mergedTTL is mergedMetadataTtlSeconds of the virtual repository.
func (r *Resolver) mergedTTL(v repository.Repository) time.Duration {
	s, ok := v.Virtual()
	if !ok || s.MergedMetadataTTLSeconds == nil {
		return time.Duration(repository.DefaultMergedMetadataTTLSeconds) * time.Second
	}
	return time.Duration(*s.MergedMetadataTTLSeconds) * time.Second
}

// valid reports whether a cached entry may still be served: not expired, and the rev_seq of every
// eligible local member as recorded.
func (r *Resolver) valid(ctx context.Context, e *mergedEntry, p *Plan) (bool, error) {
	if !e.expires.After(r.o.Now()) {
		return false, nil
	}
	if len(e.locals) == 0 {
		return true, nil
	}
	ids := make([]int64, len(e.locals))
	for i, l := range e.locals {
		ids[i] = l.ID
	}
	revs, err := r.o.Locals.RevSeqs(ctx, ids, p.Descriptor.Package)
	if err != nil {
		return false, err
	}
	for _, l := range e.locals {
		if revs[l.ID] != l.Rev {
			return false, nil
		}
	}
	return true, nil
}

// mergedResult is what a response needs of an entry; the entry itself is shared and never changes.
func (e *mergedEntry) result(now time.Time, hit bool) *Merged {
	status := e.status
	if hit {
		status = fmt.Sprintf("quader; hit; ttl=%d", max(0, int64(e.expires.Sub(now)/time.Second)))
	}
	return &Merged{Bytes: e.bytes, MergeFingerprint: e.fingerprint, Partial: e.partial, CacheStatus: status}
}

// slot is the work of one member of a merge.
type slot struct {
	part    *Part
	local   *localRev
	expires time.Time
	fetched bool
	// miss: the member does not know the package; failure: it could not be asked; refusal: its delivery rules do not deliver the
	// package (R-CUR-004), a miss whose first one answers when nothing serves (Q-CUR-8).
	failure error
	refusal error
	fatal   error
}

// build collects the document of every member the caller may use and merges them.
func (r *Resolver) build(ctx context.Context, c Caller, p *Plan, m Merger, ttl time.Duration) (*mergedEntry, error) {
	d := p.Descriptor
	slots := make([]slot, len(p.Members))
	var wg sync.WaitGroup
	for i, mem := range p.Members {
		wg.Add(1)
		// A panic in a member's slot, the format's code of a remote member included, fails the merge with the internal error a
		// handler's panic answers (R-ARCH-028); it never ends the replica.
		panics.Go(r.o.Log, "a member slot of a virtual repository's merge", func() {
			if mem.Local() {
				r.localSlot(ctx, m, mem, d, &slots[i])
			} else {
				r.remoteSlot(ctx, c, p, m, mem, &slots[i])
			}
		}, func(err error) {
			if err != nil {
				slots[i] = slot{fatal: errs.Wrap(err, "virtual.merge")}
			}
			wg.Done()
		})
	}
	wg.Wait()

	now := r.o.Now()
	e := &mergedEntry{expires: now.Add(ttl), source: sourceLocal}
	var parts []Part
	var failure, refusal error
	for _, s := range slots {
		switch {
		case s.fatal != nil:
			return nil, s.fatal
		case s.failure != nil:
			e.partial = true
			if failure == nil {
				failure = s.failure
			}
		case s.refusal != nil && refusal == nil:
			refusal = s.refusal
		}
		if s.local != nil {
			e.locals = append(e.locals, *s.local)
		}
		if s.part == nil {
			continue
		}
		parts = append(parts, *s.part)
		if s.part.Tier != TierLocal && e.source != sourceUpstream {
			e.source = sourceCache
		}
		if s.fetched {
			e.source = sourceUpstream
		}
		if !s.expires.IsZero() && s.expires.Before(e.expires) {
			e.expires = s.expires
		}
	}
	if len(parts) == 0 {
		// Step 7: the first transient failure, else the first member's rule refusal (Q-CUR-8), else 404: only when every consulted
		// member said "not found".
		e.source = sourceNone
		if failure != nil {
			return nil, failure
		}
		if refusal != nil {
			return nil, refusal
		}
		return nil, p.notFound()
	}
	res, err := m.Merge(ctx, d, parts)
	if err != nil {
		return nil, err
	}
	if len(res.LeftOut) > 0 {
		e.partial = true
		r.leftOut(ctx, p, res.LeftOut)
		if len(res.LeftOut) == len(parts) && !slices.ContainsFunc(res.LeftOut, func(l LeftOut) bool { return l.Held }) {
			// No member contributed, not even what it holds (Q-REPO-500): step 7 answers the first failure.
			e.source = sourceNone
			return nil, cmp.Or(failure, res.LeftOut[0].Cause)
		}
	}
	e.bytes = res.Doc
	e.fingerprint = mergeFingerprint(p.Fingerprint, parts, res.Doc)
	e.keep = !e.partial && e.expires.After(now)
	switch {
	case e.partial:
		e.status = statusPartial
	default:
		e.status = statusMiss
	}
	return e, nil
}

// leftOut logs the members the format left out of a merge that went on without them (R-REPO-020): the response says only
// that it is partial, so the log names the member, the cause and whether the versions it holds are still listed (held).
func (r *Resolver) leftOut(ctx context.Context, p *Plan, out []LeftOut) {
	for _, l := range out {
		r.o.Log.WarnContext(ctx, "a member was left out of a virtual repository's merged document",
			"repo", p.Virtual.Name.String(), "member", l.Member.Repo.Name.String(), "path", p.Descriptor.Path, "cause", l.Cause,
			"held", l.Held)
	}
}

func (r *Resolver) localSlot(ctx context.Context, m Merger, mem Member, d Descriptor, s *slot) {
	doc, rev, found, err := m.LocalDocument(ctx, mem, d)
	if err != nil {
		s.fatal = err
		return
	}
	// The revision is recorded whether or not the member holds a document: a package row
	// without a live version still has a rev_seq (R-ARCH-015).
	s.local = &localRev{ID: mem.ID, Rev: rev}
	if found {
		s.part = &Part{Member: mem, Tier: TierLocal, Revision: Revision{RevSeq: rev}, Doc: doc}
	}
}

func (r *Resolver) remoteSlot(ctx context.Context, c Caller, p *Plan, m Merger, mem Member, s *slot) {
	if r.o.Remotes == nil {
		s.failure = errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The remote engine is not available on this replica.")
		return
	}
	d := p.Descriptor
	doc, err := r.o.Remotes.Metadata(ctx, r.call(c, p.Virtual, mem, d))
	switch {
	case err == nil:
	case errs.IsMemberMiss(err):
		if errs.IsRuleRefusal(err) {
			s.refusal = err
		}
		return
	case errs.IsMemberFailure(err) && ctx.Err() == nil:
		s.failure = err
		return
	default:
		s.fatal = err
		return
	}
	bytes, err := doc.Bytes(ctx)
	if err != nil {
		s.fatal = err
		return
	}
	cached := map[string]bool{}
	paths, err := r.o.Remotes.CachedArtifacts(ctx, mem.ID, m.ArtifactPrefix(d))
	if err != nil {
		s.fatal = err
		return
	}
	for _, path := range paths {
		if v := m.CachedVersion(path); v != "" {
			cached[v] = true
		}
	}
	s.fetched, s.expires = doc.Fetched, doc.ExpiresAt
	s.part = &Part{
		Member: mem, Tier: TierRemote, Revision: Revision{Digest: doc.Digest}, Doc: bytes,
		CachedVersions: cached, Restricted: !mem.MayFill, Stale: doc.Stale,
	}
}

// call names a request to a remote member.
func (r *Resolver) call(c Caller, v repository.Repository, mem Member, d Descriptor) RemoteCall {
	return RemoteCall{
		Remote: mem.Repo, Addressed: v, Path: d.Path, Variant: d.Variant, Package: d.Package,
		Subject: c.Subject, Endpoint: c.Subject.Endpoint, MayFill: mem.MayFill,
	}
}

// mergeFingerprint is an input of the ETag: the plan fingerprint, then for every part the member,
// the tier, the revision it was built from and the versions the merge may take from its cache,
// then the merged bytes. A format may read more of a member than the document the engine handed
// it - NuGet reads the registration pages a remote member's index lists by address (Q-NUGET-82) -
// and a page can change while its index does not, so the revisions alone do not say when the
// merged bytes changed; their digest does. The merge is deterministic, so every replica that
// merges the same inputs computes the same fingerprint (R-NUGET-030).
func mergeFingerprint(plan [32]byte, parts []Part, merged []byte) [32]byte {
	h := sha256.New()
	h.Write(plan[:])
	for _, p := range parts {
		writeInt(h, p.Member.ID)
		h.Write([]byte{byte(p.Tier), boolByte(p.Restricted), boolByte(p.Stale)})
		writeInt(h, p.Revision.RevSeq)
		h.Write(p.Revision.Digest[:])
		versions := make([]string, 0, len(p.CachedVersions))
		for v := range p.CachedVersions {
			versions = append(versions, v)
		}
		slices.Sort(versions)
		writeInt(h, int64(len(versions)))
		for _, v := range versions {
			writeInt(h, int64(len(v)))
			h.Write([]byte(v))
		}
	}
	sum := sha256.Sum256(merged)
	h.Write(sum[:])
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// firstMatch serves the document of the first member that has it: the local members in order,
// then the remote members in order. Nothing is merged and nothing is cached here: a local document
// is cached by the rendition cache, a remote one by the remote engine.
func (r *Resolver) firstMatch(ctx context.Context, c Caller, p *Plan, m Merger) (*Merged, error) {
	repo, d := p.Virtual.Name, p.Descriptor
	var failure, refusal error
	for _, mem := range p.Local() {
		doc, rev, found, err := m.LocalDocument(ctx, mem, d)
		if err != nil {
			return nil, err
		}
		if found {
			r.m.resolved(repo.String(), sourceLocal)
			return &Merged{Bytes: doc, MergeFingerprint: mergeFingerprint(p.Fingerprint, []Part{{Member: mem, Tier: TierLocal, Revision: Revision{RevSeq: rev}}}, doc)}, nil
		}
	}
	for _, mem := range p.Remote() {
		if r.o.Remotes == nil {
			if failure == nil {
				failure = errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The remote engine is not available on this replica.")
			}
			continue
		}
		doc, err := r.o.Remotes.Metadata(ctx, r.call(c, p.Virtual, mem, d))
		switch {
		case err == nil:
		case errs.IsMemberMiss(err):
			if refusal == nil && errs.IsRuleRefusal(err) {
				refusal = err
			}
			continue
		case errs.IsMemberFailure(err) && ctx.Err() == nil:
			if failure == nil {
				failure = err
			}
			continue
		default:
			return nil, err
		}
		bytes, err := doc.Bytes(ctx)
		if err != nil {
			return nil, err
		}
		source := sourceCache
		if doc.Fetched {
			source = sourceUpstream
		}
		r.m.resolved(repo.String(), source)
		part := Part{Member: mem, Tier: TierRemote, Revision: Revision{Digest: doc.Digest}, Restricted: !mem.MayFill, Stale: doc.Stale}
		return &Merged{Bytes: bytes, MergeFingerprint: mergeFingerprint(p.Fingerprint, []Part{part}, bytes)}, nil
	}
	r.m.resolved(repo.String(), sourceNone)
	if failure != nil {
		return nil, failure
	}
	if refusal != nil {
		return nil, refusal
	}
	return nil, p.notFound()
}
