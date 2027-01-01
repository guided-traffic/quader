package gomod

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/version"
)

// What a client reads of a virtual repository (R-GO-015): the list the core merged, each version decided for the caller in the member it
// comes from; @latest and a version's .info from the first member in the resolution order that has the version; a version's .mod and
// .zip from the engine's walk of the tiers. Every handler first decides the read on the virtual repository, as on any repository.

// handleVirtualList answers `<emodule>/@v/list` of a virtual repository (R-GO-015): the merged list's releases and pre-releases the caller
// may read, oldest first; no pseudo-version (Q-GO-6).
func (f *Format) handleVirtualList(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	module := rq.Params.Get(paramModule)
	if err := authorizeModule(ctx, rq, module, rq.Path.Path); err != nil {
		return err
	}
	vs, status, err := f.virtualVersions(ctx, rq, module)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, v := range vs {
		if !version.IsPseudo(v.Version) {
			b.WriteString(v.Version)
			b.WriteByte('\n')
		}
	}
	setCacheStatus(w, status)
	return writeDoc(w, rq, mediaList, []byte(b.String()))
}

// handleVirtualLatest answers `<emodule>/@latest` of a virtual repository (R-GO-015): the merged list's choice by Q-GO-6, answered as
// that version's .info from the first member that has it; with nothing listed, the @latest of the first remote member that answers one
// (a module of pseudo-versions alone, which no list names). A pseudo-version only a copy offers counts as nothing listed while a remote
// member answers: the upstream's newest commit is not the one somebody copied.
func (f *Format) handleVirtualLatest(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	module := rq.Params.Get(paramModule)
	if err := authorizeModule(ctx, rq, module, rq.Path.Path); err != nil {
		return err
	}
	vs, _, err := f.virtualVersions(ctx, rq, module)
	if err != nil && errs.KindOf(err) != errs.NotFound {
		return err
	}
	if v, ok := latestOf(offered(vs, false)); ok {
		return f.virtualInfo(ctx, rq, w, module, v)
	}
	p, _ := latestPath(module)
	ms, plan, err := f.planMembers(ctx, rq, p)
	if err != nil {
		return err
	}
	var body []byte
	walk, err := walkMembers(ctx, rq, ms, func(m vmember) error {
		if m.pm.Tier == formats.TierLocal || !m.pm.MayFill {
			// A local member's newest version is in the merged list; a remote member the caller may not fill lists what it stored.
			return notFound(module, "")
		}
		b, _, err := remoteLatest(ctx, m.rq, module)
		body = b
		return err
	})
	if err != nil {
		return err
	}
	if walk.served == nil {
		if v, ok := latestOf(offered(vs, true)); ok {
			return f.virtualInfo(ctx, rq, w, module, v)
		}
		return walk.unserved(plan, notFound(module, ""))
	}
	return writeDoc(w, rq, mediaInfo, body)
}

// offered are the versions @latest is chosen from, the pseudo-versions only a copy offers with copies alone.
func offered(vs []vversion, copies bool) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		if copies || !v.Copied || !version.IsPseudo(v.Version) {
			out = append(out, v.Version)
		}
	}
	return out
}

// handleVirtualInfo answers `<emodule>/@v/<version>.info` of a virtual repository (R-GO-015).
func (f *Format) handleVirtualInfo(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	module, v := rq.Params.Get(paramModule), rq.Params.Get(paramVersion)
	target := formats.Target{Package: module, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if version.Check(module, v) == nil {
		target.Version = v
	}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	return f.virtualInfo(ctx, rq, w, module, v)
}

// virtualInfo answers the .info of a version from the first member in the resolution order that has it: a local member's live version
// the caller may read, with the time of its publish; a remote member's .info, a document of the metadata period, of a version it holds
// when the caller may not fill it (R-AUTHZ-008). A version that is not canonical (`master`) is a remote member's query, the first that
// answers it (R-GO-004).
func (f *Format) virtualInfo(ctx context.Context, rq *formats.Request, w http.ResponseWriter, module, v string) error {
	canonical := version.Check(module, v) == nil
	p := rq.Path.Path
	if canonical {
		p, _ = infoPath(module, v)
	}
	ms, plan, err := f.planMembers(ctx, rq, p)
	if err != nil {
		return err
	}
	var body []byte
	walk, err := walkMembers(ctx, rq, ms, func(m vmember) error {
		var err error
		switch {
		case m.pm.Tier == formats.TierLocal && canonical:
			body, err = localInfo(ctx, m.rq, module, v)
		case m.pm.Tier == formats.TierLocal:
			err = notFound(module, v)
		case !canonical:
			body, err = remoteQueryInfo(ctx, m.rq, module, v)
		default:
			if !m.pm.MayFill {
				held, herr := heldVersions(ctx, m.rq, m.rq.RepoRef(), module)
				if herr != nil {
					return herr
				}
				if !slices.Contains(held, v) {
					return notFound(module, v)
				}
			}
			body, _, err = remoteInfoDoc(ctx, m.rq, module, v)
		}
		return err
	})
	if err != nil {
		return err
	}
	if walk.served == nil {
		return walk.unserved(plan, notFound(module, v))
	}
	return writeDoc(w, rq, mediaInfo, body)
}

// localInfo is a local member's .info of a canonical version: its row while it is live and the caller may read its zip.
func localInfo(ctx context.Context, rq *formats.Request, module, v string) ([]byte, error) {
	all, _, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), module)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(all, func(r formats.VersionRow) bool { return r.Version == v })
	if i < 0 {
		return nil, notFound(module, v)
	}
	kept, err := readable(ctx, rq, module, all[i:i+1])
	if err != nil {
		return nil, err
	}
	if len(kept) == 0 {
		return nil, notFound(module, v)
	}
	return json.Marshal(info{Version: v, Time: kept[0].CreatedAt.UTC()})
}

// handleVirtualFile answers a version's .mod or .zip of a virtual repository (R-GO-015), whose read the caller passed: the engine's walk
// of the tiers after the plan's claims, a local member's item, then a remote member's cached file, then a fill through a remote member,
// whose BeforeArtifact looks the version up in its checksum database (R-GO-012). A HEAD of a zip is a probe (R-GO-013).
func (f *Format) handleVirtualFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, module, v, p string) error {
	cp := formats.Path{Path: p}
	if err := rq.Host.Resolver().Artifact(ctx, rq, cp, f.Classify(cp), immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead && rq.Route.Name == routeZip {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: module, Version: v, Files: versionFiles(module, v)})
	}
	return nil
}

// virtualVersions are the versions of a module's merged list the caller may read, oldest first, and the merge's Cache-Status. A module
// no member lists a version of for the caller is 404, unless a remote member knows it (Q-GO-36); a partial merge that lists none for
// the caller is 502, since a member that could not be asked may hold it (R-GO-011).
func (f *Format) virtualVersions(ctx context.Context, rq *formats.Request, module string) ([]vversion, string, error) {
	p, _ := listPath(module)
	cp := formats.Path{Path: p}
	m, err := rq.Host.Resolver().Metadata(ctx, rq, cp, f.Classify(cp), "")
	if err != nil {
		return nil, "", err
	}
	var merged vlist
	if err := json.Unmarshal(m.Bytes, &merged); err != nil {
		return nil, "", errs.E(errs.Internal, errs.CodeInternal, "A merged list of the Go format does not decode.", errs.WithCause(err))
	}
	vs, err := mergedReadable(ctx, rq, module, merged.Versions)
	switch {
	case err != nil:
		return nil, "", err
	case len(vs) == 0 && m.Partial:
		return nil, "", errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
			"A remote member of this repository could not be asked, and no other member lists a version of "+module+".",
			errs.WithHeader("Cache-Status", m.CacheStatus))
	case len(vs) == 0 && !merged.Known:
		return nil, "", notFound(module, "")
	}
	return vs, m.CacheStatus, nil
}

// mergedReadable keeps the merged versions the caller may read in the member each comes from (filter.go readable on the request made
// for that member: its delivery rules, the endpoint's exposure, a path pattern of a grant on that member), in the order given. A version
// of a member the repository no longer has is left out.
func mergedReadable(ctx context.Context, rq *formats.Request, module string, vs []vversion) ([]vversion, error) {
	type place struct{ version, member string }
	keep := map[place]bool{}
	var order []string
	byMember := map[string][]formats.VersionRow{}
	for _, v := range vs {
		if _, ok := byMember[v.Member]; !ok {
			order = append(order, v.Member)
		}
		byMember[v.Member] = append(byMember[v.Member], formats.VersionRow{Version: v.Version})
	}
	for _, key := range order {
		mrq, ok, err := memberRequest(rq, key)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		kept, err := readable(ctx, mrq, module, byMember[key])
		if err != nil {
			return nil, err
		}
		for _, r := range kept {
			keep[place{r.Version, key}] = true
		}
	}
	out := make([]vversion, 0, len(vs))
	for _, v := range vs {
		if keep[place{v.Version, v.Member}] {
			out = append(out, v)
		}
	}
	return out, nil
}

// authorizeModule decides the read of a module's document at p.
func authorizeModule(ctx context.Context, rq *formats.Request, module, p string) error {
	return rq.Host.Authorize(ctx, rq, formats.Target{Package: module, Path: p, Actions: []formats.Action{formats.ActionRead}})
}

// vmember is a member of a plan with the request made for it.
type vmember struct {
	pm formats.PlannedMember
	rq *formats.Request
}

// planMembers plans the request for the path and returns the members that take part in the resolution order (R-REPO-019): tier, then
// position. A path the repository's patterns or the claims keep away has none.
func (f *Format) planMembers(ctx context.Context, rq *formats.Request, p string) ([]vmember, *formats.VirtualPlan, error) {
	cp := formats.Path{Path: p}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, cp, f.Classify(cp))
	if err != nil || !plan.Admitted {
		return nil, plan, err
	}
	pms := slices.Clone(plan.Members)
	slices.SortStableFunc(pms, func(a, b formats.PlannedMember) int {
		return cmp.Or(cmp.Compare(a.Tier, b.Tier), cmp.Compare(a.Position, b.Position))
	})
	ms := make([]vmember, 0, len(pms))
	for _, pm := range pms {
		mrq, ok, err := memberRequest(rq, pm.Member.Name.String())
		if err != nil {
			return nil, nil, err
		}
		if ok {
			ms = append(ms, vmember{pm: pm, rq: mrq})
		}
	}
	return ms, plan, nil
}

// memberRequest is the request made for the member of the virtual repository whose key is key; ok is false for a key that names none of
// its active local or remote members.
func memberRequest(rq *formats.Request, key string) (*formats.Request, bool, error) {
	for _, m := range rq.Repo.Members() {
		if m.Name.String() != key {
			continue
		}
		if m.Disabled || string(m.Lifecycle) != "active" || (m.Class != formats.Local && m.Class != formats.Remote) {
			return nil, false, nil
		}
		mrq, err := rq.Member(&m)
		return mrq, err == nil, err
	}
	return nil, false, nil
}

// walkResult is what a walk over the members found: the member that answered, or the failure and the refusal it met.
type walkResult struct {
	served  *vmember
	failure error
	refusal error
}

// walkMembers asks the members in order and stops at the first that answers: a miss (errs.IsMemberMiss, a remote that may not ask its
// upstream for the caller) goes on to the next, and so does a failure of a remote member (errs.IsMemberFailure), which is the answer when
// none serves, since "not found" would be false about a version that may exist; any other error ends the request. A walk is a resolution
// of the virtual repository and is counted by the tier that served it (R-REPO-047).
func walkMembers(ctx context.Context, rq *formats.Request, ms []vmember, try func(m vmember) error) (walkResult, error) {
	var res walkResult
	for i := range ms {
		err := try(ms[i])
		switch {
		case err == nil:
			res.served = &ms[i]
			source := formats.ResolvedLocal
			if ms[i].pm.Tier != formats.TierLocal {
				source = formats.ResolvedCache
			}
			rq.Host.Resolver().Resolved(rq, source)
			return res, nil
		case ctx.Err() != nil:
			return res, err
		case errs.IsMemberMiss(err) || isOffline(err):
			if res.refusal == nil && errs.IsRuleRefusal(err) {
				res.refusal = err
			}
		case errs.IsMemberFailure(err):
			res.failure = cmp.Or(res.failure, err)
		default:
			return res, err
		}
	}
	rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
	return res, nil
}

// unserved is the answer of a walk that no member served: a member's failure first, then a refusal of a member's delivery rules, then
// the plan's not-found sentence or the format's own.
func (r walkResult) unserved(plan *formats.VirtualPlan, missing error) error {
	return cmp.Or(r.failure, r.refusal, plan.Unknown(missing))
}
