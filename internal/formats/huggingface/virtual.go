package huggingface

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The class virtual (R-HF-035, R-HF-046, Q-HF-79, Q-HF-112). A package, a model or a dataset (datasets/{id}), resolves by its package name
// to one member per request, and every route of the request answers from it through the handler a request addressed to the member runs,
// on a request derived for it (formats.Request.Member): a package's commits, listing, files and names come from one place and are never
// merged, and a model and the dataset of its ID resolve apart. A write runs the class local's handler on a request for
// the deployment target that keeps the virtual repository as the addressed one, so every URL the answer names (url, commitUrl, the LFS
// URLs, casUrl), every upload grant and every Xet token names the virtual repository the client was given.
//
//	read, no commit named:  local members with the package ─▶ remote members whose cache holds its document ─▶ the upstreams of the
//	                        remote members the caller may fill
//	read, a commit named:   local members with the commit ─▶ remote members whose cache holds it ─▶ the upstreams, as above
//	write (R-HF-021):       the deployment target, a local member (405 no_deploy_target without one)

// Virtual returns the format's virtual adapter.
func (Format) Virtual() formats.VirtualAdapter { return virtualAdapter{} }

// virtualAdapter declares that nothing is merged: every path is served by one member.
type virtualAdapter struct{}

var _ formats.VirtualAdapter = virtualAdapter{}

// Strategy: every path is served by the one member its package resolves to.
func (virtualAdapter) Strategy(formats.Path) formats.Strategy { return formats.FirstMatch }

// Merge is never asked: no path is merged (Strategy), and the handlers never ask Resolver.Metadata.
func (virtualAdapter) Merge(context.Context, *formats.Request, formats.Path, []formats.MemberDocument) (formats.MergeResult, error) {
	return formats.MergeResult{}, errNoMerge()
}

// LocalDocument is never asked: the merged-metadata cache of the virtual engine keeps no Hugging Face document.
func (virtualAdapter) LocalDocument(context.Context, *formats.Request, formats.RepoRef, formats.Path, string) ([]byte, formats.RevSeq, bool, error) {
	return nil, 0, false, errNoMerge()
}

// ArtifactPrefix: no merge lists the versions a member has cached.
func (virtualAdapter) ArtifactPrefix(string) string { return "" }

func errNoMerge() error {
	return errs.E(errs.Internal, errs.CodeInternal, "The Hugging Face format merges no document of its members.")
}

// resolvedFromHeader names the member that answered (R-REPO-019); it is never sent on an endpoint with exposure rules (R-EP-018).
const resolvedFromHeader = "Quader-Resolved-From"

// forVirtual gives the class virtual every route that names a package: a write that serves the class local runs on the deployment target
// (onTarget), a read through the member the package resolves to (throughMember). The Xet writes are among them whatever their
// handlers are, so a write row gets the class virtual without code of its own. A page and whoami answer as on any class.
func (f Format) forVirtual(routes []formats.Route) {
	for i := range routes {
		r := &routes[i]
		switch {
		case r.Kind.RequestKind() == formats.KindWrite && r.ServesClass(formats.Local):
			if !r.ServesClass(formats.Virtual) {
				r.Classes = append(slices.Clip(r.Classes), formats.Virtual)
			}
			r.Handler = onTarget(r.Handler)
		case r.PackageParam != "" && r.Kind != formats.Computed && r.ServesClass(formats.Virtual):
			r.Handler = f.throughMember(r.Handler)
		}
	}
}

// onTarget runs a write of a virtual repository on its deployment target (R-HF-035, R-REPO-021): the handler of the class local on a
// request for the target, whose addressed repository stays the virtual one. The decision point refused the write without a target
// already (405 no_deploy_target); a target that is no local repository is refused here. A package the target does not hold is 404
// RepoNotFound naming the target, so that a client that finds it through the virtual repository is told where its write went.
func onTarget(h formats.HandlerFunc) formats.HandlerFunc {
	return func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
		if rq.Repo == nil || rq.Repo.Class != formats.Virtual {
			return h(ctx, rq, w)
		}
		target, err := rq.Host.Resolver().DeployTarget(ctx, rq)
		if err != nil {
			return err
		}
		if target.Class != formats.Local {
			return errs.E(errs.MethodNotAllowed, errs.CodeNoDeployTarget, "The deployment target of the virtual repository is not a local repository.",
				errs.WithAllow(http.MethodGet, http.MethodHead))
		}
		trq, err := rq.Member(target)
		if err != nil {
			return err
		}
		return namingTarget(h(ctx, trq, w), target.Name.String(), rq.Params.Get(paramModel))
	}
}

// namingTarget words a 404 RepoNotFound of a write on the deployment target with the target's key and the package's kind; every other
// answer is the handler's. A package the caller may not read in the target answers the same sentence as one the target does not hold
// (R-AUTHZ-016).
func namingTarget(err error, target, pkg string) error {
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.NotFound || e.Headers[headerErrorCode] != codeRepoNotFound {
		return err
	}
	what := "the model or dataset"
	if pkg != "" {
		what = named(pkg)
	}
	return errs.E(errs.NotFound, e.Code, "The deployment target "+target+" of this virtual repository does not hold "+what+".",
		errs.WithHeader(headerErrorCode, codeRepoNotFound), errs.WithCause(err))
}

// throughMember serves a read of a package through a virtual repository from the member the package resolves to; a request to any
// other class is the handler's.
func (f Format) throughMember(h formats.HandlerFunc) formats.HandlerFunc {
	return func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
		if rq.Repo == nil || rq.Repo.Class != formats.Virtual {
			return h(ctx, rq, w)
		}
		id := rq.Params.Get(paramModel)
		if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: id, Path: InfoPath(id), Actions: readAction()}); err != nil {
			return err
		}
		m, err := f.resolvePackage(ctx, rq, id, rq.Params.Get(paramRev))
		if err != nil {
			return err
		}
		rw := &resolvedWriter{ResponseWriter: w}
		if !rq.Endpoint.Rules {
			rw.from = m.rq.Repo.Name.Key
		}
		if err := h(ctx, m.rq, rw); err != nil {
			return err
		}
		rq.Host.Resolver().Resolved(rq, m.source)
		return nil
	}
}

// resolved is the member a package resolved to, with the request derived for it and the tier that holds the package.
type resolved struct {
	rq     *formats.Request
	source formats.ResolutionSource
}

// resolvePackage finds the member of the request's virtual repository that serves the package (R-HF-035, R-HF-046, R-REPO-019): the plan
// for the package's document, api/models/{id} or api/datasets/{id} (patterns, pin rules, claims and the members the caller may read),
// then the first member in three tiers that holds the package, or with a commit named the commit: the local members, the caches of the remote members without a request to an upstream,
// the upstreams of the remote members the caller may fill. A member's delivery rules that refuse the package are a miss, whose refusal is
// the answer when no member holds it; a member that cannot be asked is a miss whose failure is the answer before both (R-REPO-019 step 7).
func (f Format) resolvePackage(ctx context.Context, rq *formats.Request, id, rev string) (resolved, error) {
	doc := formats.Path{Path: InfoPath(id)}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, doc, f.Classify(doc))
	if err != nil {
		return resolved{}, err
	}
	var locals, remotes []*formats.Request
	if plan.Admitted {
		if locals, remotes, err = plannedMembers(rq, plan); err != nil {
			return resolved{}, err
		}
	}
	commit, byCommit := CommitOf(rev)
	w := memberWalk{id: id, rev: rev, commit: commit, byCommit: byCommit}
	for _, tier := range []struct {
		members []*formats.Request
		source  formats.ResolutionSource
		holds   func(context.Context, *formats.Request) (bool, error)
	}{
		{locals, formats.ResolvedLocal, w.localHolds},
		{remotes, formats.ResolvedCache, w.cacheHolds},
		{mayFill(remotes, plan), formats.ResolvedUpstream, w.upstreamHolds},
	} {
		for _, mrq := range tier.members {
			ok, err := w.try(ctx, mrq, tier.holds)
			if err != nil {
				return resolved{}, err
			}
			if ok {
				return resolved{rq: mrq, source: tier.source}, nil
			}
		}
	}
	rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
	switch {
	case w.failure != nil:
		return resolved{}, asAddressed(rq, w.failure)
	case w.refusal != nil:
		return resolved{}, w.refusal
	}
	return resolved{}, plan.Unknown(repoNotFound(id))
}

// plannedMembers derives a request for each member of the plan, the local members and the remote ones, each in the plan's order.
func plannedMembers(rq *formats.Request, plan *formats.VirtualPlan) (locals, remotes []*formats.Request, err error) {
	all := rq.Repo.Members()
	for _, pm := range plan.Members {
		for i := range all {
			if all[i].Name != pm.Member.Name {
				continue
			}
			mrq, err := rq.Member(&all[i])
			if err != nil {
				return nil, nil, err
			}
			if pm.Tier == formats.TierLocal {
				locals = append(locals, mrq)
			} else {
				remotes = append(remotes, mrq)
			}
			break
		}
	}
	return locals, remotes, nil
}

// mayFill are the remote members whose upstream the caller may have asked (R-AUTHZ-008), in order.
func mayFill(remotes []*formats.Request, plan *formats.VirtualPlan) []*formats.Request {
	out := make([]*formats.Request, 0, len(remotes))
	for _, mrq := range remotes {
		for _, pm := range plan.Members {
			if pm.Member.Name == mrq.Repo.Name && pm.MayFill {
				out = append(out, mrq)
			}
		}
	}
	return out
}

// memberWalk is the state of one resolution: what is asked, and the first refusal and failure the members answered.
type memberWalk struct {
	id, rev, commit  string
	byCommit         bool
	refusal, failure error
}

// try asks one member whether it holds what the request names, after the caller's read of the package there and, for a remote member, its
// delivery rules. A miss, a refusal and a failure go on; any other error ends the resolution.
func (w *memberWalk) try(ctx context.Context, mrq *formats.Request, holds func(context.Context, *formats.Request) (bool, error)) (bool, error) {
	allowed, err := mrq.Host.PathsAllowed(ctx, mrq, formats.ActionRead, []string{InfoPath(w.id)})
	if err != nil {
		return false, err
	}
	if len(allowed) != 1 || !allowed[0] {
		return false, nil
	}
	ok, err := holds(ctx, mrq)
	if err == nil && ok && !isLocal(mrq) {
		err = formats.Undelivered(mrq, w.id, w.commit, rules.KindDocument)
	}
	switch {
	case err == nil:
		return ok, nil
	case ctx.Err() != nil:
		return false, err
	case errs.IsMemberMiss(err):
		if w.refusal == nil && errs.IsRuleRefusal(err) {
			w.refusal = err
		}
		return false, nil
	case errors.Is(err, formats.ErrOffline) || errs.IsMemberFailure(err):
		w.failure = cmp.Or(w.failure, err)
		return false, nil
	}
	return false, err
}

// localHolds says whether a local member holds the package, or the commit named.
func (w *memberWalk) localHolds(ctx context.Context, mrq *formats.Request) (bool, error) {
	st, err := localStore(mrq)
	if err != nil {
		return false, err
	}
	if w.byCommit {
		_, found, err := st.LocalCommit(ctx, mrq.RepoRef().ID, w.id, w.commit)
		return found, err
	}
	return st.LocalPackageExists(ctx, mrq.RepoRef().ID, w.id)
}

// cacheHolds says whether a remote member's cache holds a document of the package, or of the commit named, without a request to its
// upstream: the commit's info or listing; else the revision's info or the info of the default branch; else the name the upstream moved the
// package to, which the member answers with the redirect to it (moved.go).
func (w *memberWalk) cacheHolds(ctx context.Context, mrq *formats.Request) (bool, error) {
	paths := []string{RevisionInfoPath(w.id, w.commit), ListingPath(w.id, w.commit)}
	if !w.byCommit {
		paths = []string{RevisionInfoPath(w.id, cmp.Or(w.rev, defaultRevision)), InfoPath(w.id)}
	}
	cv := *mrq
	cv.CacheView = true
	for _, p := range paths {
		doc, err := mrq.Host.Remote().Metadata(ctx, &cv, formats.Path{Path: p}, "")
		switch {
		case err == nil && !doc.Status.Negative:
			return true, nil
		case err != nil && errs.KindOf(err) != errs.NotFound:
			return false, err
		}
	}
	err := askName(ctx, &cv, w.id)
	if moveIn(err) != nil {
		return true, nil //nolint:nilerr // the member answers a former name with its redirect
	}
	return false, err
}

// upstreamHolds asks a remote member's upstream for the revision through the member's cache (R-HF-004): a package the upstream has holds
// a branch or a tag it lacks too, which the member answers 404 RevisionNotFound; a commit the upstream lacks is a miss, so that the next
// member that holds it serves it. A package the upstream has under another name is held as well (moved.go).
func (w *memberWalk) upstreamHolds(ctx context.Context, mrq *formats.Request) (bool, error) {
	rev := w.rev
	if w.byCommit {
		rev = w.commit
	}
	_, err := resolveRevision(ctx, mrq.Host, mrq, w.id, rev)
	if moveIn(err) != nil {
		_ = askName(ctx, mrq, w.id) // asked here, the name is stored when the member's handler reads it
		return true, nil            //nolint:nilerr // the member answers a former name with its redirect
	}
	if e, ok := errs.As(err); ok && e.Kind == errs.NotFound && !w.byCommit && e.Headers[headerErrorCode] == codeRevisionNotFound {
		return true, nil
	}
	if errs.KindOf(err) == errs.NotFound {
		return false, nil
	}
	return err == nil, err
}

// resolvedWriter puts Quader-Resolved-From on the answer of the member that serves it when its status line goes out, so a member that
// answers with an error leaves no header behind.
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

// asAddressed words a member's failure as the addressed repository's on an endpoint with exposure rules (R-EP-018), keeping its kind,
// code and Retry-After.
func asAddressed(rq *formats.Request, err error) error {
	e, ok := errs.As(err)
	if !rq.Endpoint.Rules || !ok {
		return err
	}
	return errs.E(e.Kind, e.Code, rq.Repo.Name.String()+" could not answer the request.", errs.WithCause(err), errs.WithRetryAfter(e.RetryAfter))
}
