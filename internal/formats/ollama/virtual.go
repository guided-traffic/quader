package ollama

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The virtual class (R-OLL-015). The platform's virtual engine plans a request (the repository's patterns, the pin rules and claims, the
// members the caller may read and fill); the format walks the members itself, because what it serves is no document to merge: a manifest
// and a blob are one object each, a tag is taken from the first member that has it, and Ollama sends no tags list. A member is asked
// through the handler a direct request uses, on a request derived for it (formats.Request.Member), so it answers as it does when
// addressed and every decision about it still names the virtual repository as the addressed one. The writes are decided and committed on
// the deploy target (writeRequest) and answered for the virtual repository the client addressed.
//
//	tag:          local members in order ─▶ remote members in order (each through its remote request path)
//	digest, blob: local members ─▶ the remote members' caches ─▶ the upstreams of the remote members the caller may fill

// Virtual returns the format's virtual adapter.
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{} }

// virtualAdapter declares that nothing is merged: every path is served by one member.
type virtualAdapter struct{}

var _ formats.VirtualAdapter = virtualAdapter{}

// Strategy: every path is a tag, a manifest or a blob, which one member serves.
func (virtualAdapter) Strategy(formats.Path) formats.Strategy { return formats.FirstMatch }

// Merge is never asked: no path is merged (Strategy), and the handlers never ask Resolver.Metadata.
func (virtualAdapter) Merge(context.Context, *formats.Request, formats.Path, []formats.MemberDocument) (formats.MergeResult, error) {
	return formats.MergeResult{}, errNoMerge()
}

// LocalDocument is never asked: the merged-metadata cache of the virtual engine keeps no Ollama document.
func (virtualAdapter) LocalDocument(context.Context, *formats.Request, formats.RepoRef, formats.Path, string) ([]byte, formats.RevSeq, bool, error) {
	return nil, 0, false, errNoMerge()
}

// ArtifactPrefix: no merge lists the versions a member has cached.
func (virtualAdapter) ArtifactPrefix(string) string { return "" }

func errNoMerge() error {
	return errs.E(errs.Internal, errs.CodeInternal, "The Ollama format merges no document of its members.")
}

// resolvedFromHeader names the member that answered (R-REPO-019); it is never sent on an endpoint with exposure rules (R-EP-018).
const resolvedFromHeader = "Quader-Resolved-From"

// vmember is a member of a plan with the request derived for it.
type vmember struct {
	pm formats.PlannedMember
	rq *formats.Request
}

// members plans the request for the canonical path and returns the members that take part, local members first, then remote ones, each in
// member order, and the plan, whose Unknown words a walk's not-found answer (R-REPO-072).
func (f *Format) members(ctx context.Context, rq *formats.Request, path string) (locals, remotes []vmember, plan *formats.VirtualPlan, err error) {
	p := formats.Path{Path: path}
	if plan, err = rq.Host.Resolver().Plan(ctx, rq, p, f.Classify(p)); err != nil || !plan.Admitted {
		return nil, nil, plan, err
	}
	all := rq.Repo.Members()
	for _, pm := range plan.Members {
		for i := range all {
			if all[i].Name != pm.Member.Name {
				continue
			}
			mrq, err := rq.Member(&all[i])
			if err != nil {
				return nil, nil, nil, err
			}
			if pm.Tier == formats.TierLocal {
				locals = append(locals, vmember{pm, mrq})
			} else {
				remotes = append(remotes, vmember{pm, mrq})
			}
			break
		}
	}
	return locals, remotes, plan, nil
}

// resolvedWriter puts Quader-Resolved-From on the answer of the member that serves it when its status line goes out, so a member that
// answers with an error leaves no header behind; wrote says the answer has started.
type resolvedWriter struct {
	http.ResponseWriter
	from  string
	wrote bool
}

func (w *resolvedWriter) start() {
	if w.wrote {
		return
	}
	w.wrote = true
	if w.from != "" {
		w.Header().Set(resolvedFromHeader, w.from)
	}
}

func (w *resolvedWriter) WriteHeader(code int) {
	w.start()
	w.ResponseWriter.WriteHeader(code)
}

func (w *resolvedWriter) Write(b []byte) (int, error) {
	w.start()
	return w.ResponseWriter.Write(b)
}

func (w *resolvedWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// step is one attempt of a walk: serve the answer from a member.
type step struct {
	m   vmember
	run func(w http.ResponseWriter) error
}

// walk tries the steps in order and serves the first that answers, and counts the resolution by the tier that served (R-REPO-047). A
// miss of a member (errs.IsMemberMiss) goes on; so does a failure of a member (offline, its upstream unusable, its object lost), which is
// the answer when nothing serves, since "not found" would be false (R-REPO-019 step 7); a refusal of a member's delivery rules is the
// answer after a failure and before "not found" (R-CUR-004). Any other error, a gate's refusal among them, or one after the answer has
// started, ends the walk with the member's answer (R-MAL-018).
func walk(ctx context.Context, rq *formats.Request, w http.ResponseWriter, steps []step, unknown func() error) error {
	var failure, refusal error
	for _, s := range steps {
		rw := &resolvedWriter{ResponseWriter: w}
		if !rq.Endpoint.Rules {
			rw.from = s.m.pm.Member.Name.Key
		}
		err := s.run(rw)
		switch {
		case err == nil:
			rq.Host.Resolver().Resolved(rq, servedBy(s.m, w.Header().Get("Cache-Status")))
			return nil
		case rw.wrote || ctx.Err() != nil:
			return err
		case errs.IsMemberMiss(err):
			if refusal == nil && errs.IsRuleRefusal(err) {
				refusal = err
			}
		case errors.Is(err, formats.ErrOffline) || errs.IsMemberFailure(err):
			failure = cmp.Or(failure, err)
		default:
			return err
		}
	}
	rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
	switch {
	case failure != nil:
		return asAddressed(rq, failure)
	case refusal != nil:
		return refusal
	}
	return unknown()
}

// servedBy is the tier of a member that served: local, the upstream when a remote member's Cache-Status says its answer was forwarded,
// otherwise the remote member's cache.
func servedBy(m vmember, cacheStatus string) formats.ResolutionSource {
	switch {
	case m.pm.Tier == formats.TierLocal:
		return formats.ResolvedLocal
	case strings.Contains(cacheStatus, "fwd=uri-miss"), strings.Contains(cacheStatus, "fwd=stale") && strings.Contains(cacheStatus, "fwd-status=2"):
		return formats.ResolvedUpstream
	}
	return formats.ResolvedCache
}

// asAddressed words a member's failure as the addressed repository's on an endpoint with exposure rules (R-EP-018), keeping its kind,
// code and Retry-After.
func asAddressed(rq *formats.Request, err error) error {
	e, ok := errs.As(err)
	if !rq.Endpoint.Rules || !ok {
		return err
	}
	return errs.E(e.Kind, e.Code, rq.Repo.Name.String()+" could not answer the request.", errs.WithCause(err), errs.WithRetryAfter(e.RetryAfter))
}

// virtualManifestGet is GET and HEAD of a manifest through a virtual repository. A tag is asked of the local members, then of every
// remote member through its remote request path, each in member order: a remote member's stored tag is not preferred over an earlier
// member's upstream, so a tag is the one the first member that has it names. A manifest by digest is one object, read as a blob is.
func (f *Format) virtualManifestGet(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, ref := rq.Params.Get(paramName), rq.Params.Get(paramReference)
	if strings.Contains(ref, ":") {
		if !ValidDigest(ref) {
			return errManifestUnknown()
		}
		return f.virtualByDigest(ctx, rq, w, name, ref, manifestLookup())
	}
	tag, ok := FoldTag(ref)
	if !ok {
		return errManifestUnknown()
	}
	path := TagPath(name, tag)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Version: tag, Path: path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	locals, remotes, plan, err := f.members(ctx, rq, path)
	if err != nil {
		return err
	}
	steps := make([]step, 0, len(locals)+len(remotes))
	for _, m := range append(locals, remotes...) {
		steps = append(steps, step{m, func(w http.ResponseWriter) error { return f.handleManifestGet(ctx, m.rq, w) }})
	}
	return walk(ctx, rq, w, steps, func() error { return plan.Unknown(errManifestUnknown()) })
}

// virtualBlobGet is GET and HEAD of a blob through a virtual repository. Its Location, on the bound host, names the virtual repository's
// URL, the request's own: its grant is bound to the caller's credential and decided at use on the virtual repository (R-OLL-007).
func (f *Format) virtualBlobGet(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	digest := rq.Params.Get(paramDigest)
	if !ValidDigest(digest) {
		return errBlobUnknown()
	}
	return f.virtualByDigest(ctx, rq, w, rq.Params.Get(paramName), digest, blobLookup())
}

// lookup is what differs between a manifest and a blob taken by digest.
type lookup struct {
	pathOf      func(name, digest string) string
	contentType string
	unknown     func() error
	// get is the member's own handler of the request; located says that its 200 carries the Location of R-OLL-007.
	get     func(f *Format) formats.HandlerFunc
	located bool
	// undelivered is the remote member's delivery decision of the item, which its own handler makes before it reads the item.
	undelivered func(ctx context.Context, mrq *formats.Request, name, digest string) error
}

// manifestLookup and blobLookup are functions, not values: a value would make the handlers it names depend on themselves at
// initialization.
func manifestLookup() lookup {
	return lookup{
		pathOf: ManifestPath, unknown: errManifestUnknown, get: func(f *Format) formats.HandlerFunc { return f.handleManifestGet },
		undelivered: func(ctx context.Context, mrq *formats.Request, name, digest string) error {
			return digestUndelivered(ctx, mrq, name, digest, rules.KindArtifact)
		},
	}
}

func blobLookup() lookup {
	return lookup{
		pathOf: BlobPath, contentType: blobContentType, unknown: errBlobUnknown, located: true,
		get: func(f *Format) formats.HandlerFunc { return f.handleBlobGet },
		undelivered: func(_ context.Context, mrq *formats.Request, name, _ string) error {
			return formats.Undelivered(mrq, name, "", rules.KindArtifact)
		},
	}
}

// virtualByDigest serves a manifest or a blob by digest from the three tiers of R-REPO-019 step 6, the first that holds it: the local
// members, in order; the caches of the remote members, without asking an upstream; then the upstreams of the remote members the caller
// may fill. The bytes are the same wherever they are found, so a model's blobs come from the member that served its manifest only when no
// member before it holds them.
func (f *Format) virtualByDigest(ctx context.Context, rq *formats.Request, w http.ResponseWriter, name, digest string, l lookup) error {
	path := l.pathOf(name, digest)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	locals, remotes, plan, err := f.members(ctx, rq, path)
	if err != nil {
		return err
	}
	location := ""
	if l.located {
		if location, err = discoveryLocation(rq); err != nil {
			return err
		}
	}
	get := func(m vmember) func(http.ResponseWriter) error {
		return func(w http.ResponseWriter) error { return l.get(f)(ctx, m.rq, w) }
	}
	steps := make([]step, 0, len(locals)+2*len(remotes))
	for _, m := range locals {
		steps = append(steps, step{m, get(m)})
	}
	for _, m := range remotes {
		steps = append(steps, step{m, func(w http.ResponseWriter) error { return serveCached(ctx, m.rq, w, name, digest, location, l) }})
	}
	for _, m := range remotes {
		if m.pm.MayFill {
			steps = append(steps, step{m, get(m)})
		}
	}
	return walk(ctx, rq, w, steps, func() error { return plan.Unknown(l.unknown()) })
}

// serveCached serves what a remote member's cache holds of the digest, without a request to its upstream, after the caller's read of it
// there and the member's delivery rules. An item that is not cached, or that the caller may not read there, is a miss.
func serveCached(ctx context.Context, mrq *formats.Request, w http.ResponseWriter, name, digest, location string, l lookup) error {
	path := l.pathOf(name, digest)
	allowed, err := mrq.Host.PathsAllowed(ctx, mrq, formats.ActionRead, []string{path})
	if err != nil {
		return err
	}
	if len(allowed) != 1 || !allowed[0] {
		return l.unknown()
	}
	it, ok, err := mrq.Host.Remote().Cached(ctx, mrq, formats.Path{Path: path})
	if err != nil {
		return err
	}
	if !ok {
		return l.unknown()
	}
	if err := l.undelivered(ctx, mrq, name, digest); err != nil {
		return err
	}
	vw := validatorWriter{ResponseWriter: w, digest: digest, contentType: l.contentType, location: location}
	return mrq.Host.Items().Serve(ctx, storedValidators(mrq), vw, it, formats.ServeStored)
}

// writeRequest is the request a write is decided and committed on: rq itself for a local repository, a request made for the deploy target
// of a virtual one (R-OLL-015, R-REPO-021). The decision point refuses a write to a virtual repository without a deploy target before a
// handler runs (405 no_deploy_target); the 405 here is the defence behind it.
func writeRequest(ctx context.Context, rq *formats.Request) (*formats.Request, error) {
	if rq.Repo.Class != formats.Virtual {
		return rq, nil
	}
	target, err := rq.Host.Resolver().DeployTarget(ctx, rq)
	if err != nil {
		return nil, err
	}
	if target.Class != formats.Local {
		return nil, errs.E(errs.MethodNotAllowed, errs.CodeNoDeployTarget, "The deployment target of the virtual repository is not a local repository.",
			errs.WithAllow(http.MethodGet, http.MethodHead))
	}
	return rq.WriteTarget(target), nil
}

// linkFromMembers is the link step of a manifest pushed through a virtual repository: Ollama asks HEAD of each blob before it uploads it
// and skips a blob the virtual repository answers, which a member other than the deploy target may have answered. Every blob the manifest
// names that the target lacks (a model's config and layers; a list's children, then the children's config and layers) is linked into the
// target from the member that holds it, a local member or a remote member's cache, never an upstream, when the caller may read it there:
// the source is the virtual repository by name, so a link reaches only what a pull could (R-OLL-015, as R-OCI-028 has it). What cannot be
// linked is left to the reference check, which answers MANIFEST_BLOB_UNKNOWN.
func linkFromMembers(ctx context.Context, addr, rq *formats.Request, st Store, name string, m *Manifest) error {
	digests := make([]string, 0, len(m.Children))
	for _, c := range m.Children {
		digests = append(digests, c.Digest)
	}
	for _, d := range m.Blobs() {
		digests = append(digests, d.Digest)
	}
	if err := linkMissing(ctx, addr, rq, st, name, digests); err != nil || !m.IsList() {
		return err
	}
	children, err := readChildren(ctx, name, m, manifestReader(rq))
	if err != nil {
		return nil //nolint:nilerr // a child that is not stored, or no model, is the reference check's answer
	}
	digests = digests[:0]
	for _, c := range children {
		for _, d := range c.Blobs() {
			digests = append(digests, d.Digest)
		}
	}
	return linkMissing(ctx, addr, rq, st, name, digests)
}

// linkMissing links each blob of the name that the deploy target does not hold from the virtual repository. The caller needs deploy on
// the target's path; a blob no member holds for the caller is not linked and is no error here.
func linkMissing(ctx context.Context, addr, rq *formats.Request, st Store, name string, digests []string) error {
	paths := make([]string, 0, len(digests))
	seen := map[string]bool{}
	for _, d := range digests {
		if p := BlobPath(name, d); !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	stored, err := st.ExistingItems(ctx, nil, rq.RepoRef().ID, paths)
	if err != nil {
		return err
	}
	for _, p := range paths {
		if _, ok := stored[p]; ok {
			continue
		}
		if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: p, Actions: []formats.Action{formats.ActionDeploy}}); err != nil {
			return err
		}
		_, err := rq.Host.Ingest().Link(ctx, rq, formats.SourceRef{Repo: addr.Repo.Name, Path: p},
			formats.Commit{Path: formats.Path{Path: p}, MediaType: blobContentType})
		if err != nil && errs.KindOf(err) != errs.NotFound {
			return err
		}
	}
	return nil
}
