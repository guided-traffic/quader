package rubygems

import (
	"bytes"
	"cmp"
	"context"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/qname"
)

// The virtual class (R-GEMS-019 to R-GEMS-021): each gem name whole from one member, the first in the resolution order that holds it
// after the claims, pins and patterns (Q-GEMS-23), chosen by the build of the index (handlers_built.go, build.go); a push and a yank to
// the deploy target. The core resolves no path of it.
//
//	versions, names, specs files ─▶ the build (handlers_built.go)
//	info/<name>                  ─▶ the member the build took the name's versions line from (Q-GEMS-19941)
//	                                a name the build does not list: the members of its plan in order, the first whose info answers
//	gems/<full>.gem, .rz         ─▶ that member's file; no other member is asked
//	POST api/v1/gems, yank       ─▶ the deploy target (writeTarget)

// resolvedFromHeader names the member that served a file (R-REPO-019); an endpoint with exposure rules sends none (R-EP-018).
const resolvedFromHeader = "Quader-Resolved-From"

// virtualFacts are the descriptor's rows of the class virtual (R-GEMS-001, R-GEMS-019): the class; priority members are the format's.
func virtualFacts(d *formats.Descriptor) { d.Classes = append(d.Classes, formats.Virtual) }

// Virtual returns the format's virtual adapter.
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{} }

// virtualAdapter is what the format contributes to the core's virtual resolution: nothing is resolved by the core, so no path is merged
// (Strategy) and Merge and LocalDocument are never asked.
type virtualAdapter struct{}

var _ formats.VirtualAdapter = virtualAdapter{}

// Strategy: no path is merged by the core; the handlers choose each name's member.
func (virtualAdapter) Strategy(formats.Path) formats.Strategy { return formats.FirstMatch }

// Merge is never asked: no path is merged by the core.
func (virtualAdapter) Merge(context.Context, *formats.Request, formats.Path, []formats.MemberDocument) (formats.MergeResult, error) {
	return formats.MergeResult{}, errNoCoreMerge()
}

// LocalDocument is never asked: the merged-metadata cache keeps no RubyGems document.
func (virtualAdapter) LocalDocument(context.Context, *formats.Request, formats.RepoRef, formats.Path, string) ([]byte, formats.RevSeq, bool, error) {
	return nil, 0, false, errNoCoreMerge()
}

// ArtifactPrefix: a name's files are not below one prefix per package.
func (virtualAdapter) ArtifactPrefix(string) string { return "" }

func errNoCoreMerge() error {
	return errs.E(errs.Internal, errs.CodeInternal, "The RubyGems format chooses a virtual repository's members in its own handlers, not in the core.")
}

// vmember is a member of a name's plan with the request made for it.
type vmember struct {
	pm formats.PlannedMember
	rq *formats.Request
}

func (m *vmember) local() bool { return m.pm.Tier == formats.TierLocal }

// memberRequest is the request made for the member of the virtual repository that key names; ok is false for a key that names none of
// its active local or remote members.
func memberRequest(rq *formats.Request, key qname.Repo) (*formats.Request, bool, error) {
	for _, m := range rq.Repo.Members() {
		if m.Name != key {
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

// infoRequest is a member's request of info/<name>: what the member's handleInfo reads, without the validators and the range of the
// request it is made for.
func (f *Format) infoRequest(ctx context.Context, mrq *formats.Request, name string) *formats.Request {
	irq := *mrq
	p := names.InfoPath(name)
	irq.Path, irq.Escaped, irq.Params = formats.Path{Path: p}, "/"+p, formats.Params{paramName: name}
	if i := slices.IndexFunc(f.routes, func(r formats.Route) bool { return r.Name == routeInfo }); i >= 0 {
		irq.Route = &f.routes[i]
	}
	if mrq.Request != nil {
		irq.Request = mrq.Clone(ctx)
		for _, h := range []string{"If-None-Match", "If-Modified-Since", "Range", "If-Range"} {
			irq.Header.Del(h)
		}
	}
	return &irq
}

// captured is a member's answer kept until the walk chose it.
type captured struct {
	h    http.Header
	code int
	body bytes.Buffer
}

func (c *captured) Header() http.Header { return c.h }

func (c *captured) WriteHeader(code int) {
	if c.code == 0 {
		c.code = code
	}
}

func (c *captured) Write(p []byte) (int, error) {
	c.WriteHeader(http.StatusOK)
	return c.body.Write(p)
}

// builtFrom is the member the stored build took a name from (Q-GEMS-19941). ok is false for a name the build does not list or nobody
// served when it was made, before the first build, and for a member the settings in effect no longer take the name from: one that left the repository or is switched off, one
// a claim, a pin rule, a pattern or its delivery rules keep the name from. A setting so applies at once, not with the build it asked for.
func builtFrom(ctx context.Context, rq *formats.Request, name string) (int64, bool, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return 0, false, err
	}
	id, ok, err := st.BuildMember(ctx, rq.RepoRef().ID, name)
	if err != nil || !ok || id == 0 {
		return 0, false, err
	}
	ms := buildMembers(rq)
	i := slices.IndexFunc(ms, func(m BuildMember) bool { return m.Ref.ID == id })
	if i < 0 {
		return 0, false, nil
	}
	away, err := searchguard.KeepsPackage(ctx, rq, ms[i].Ref, name)
	return id, err == nil && !away, err
}

// owner is the member a name is served from (R-GEMS-019), with the answer of its info/<name>: the member the build took the name's
// versions line from, and no other, so that the info and the files agree with the line a client read; for a name the build does not list,
// of the members of the name's plan, local before remote and each in its position, the first whose info answers the caller. There a miss
// goes on to the next member, and so does a failure of a remote member, which is the answer when none serves (R-REPO-019 step 7); any
// other error ends the request. m is nil when no member serves the name, and err then the answer.
func (f *Format) owner(ctx context.Context, rq *formats.Request, name string) (*vmember, *captured, error) {
	p := formats.Path{Path: names.InfoPath(name)}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, p, f.Classify(p))
	if err != nil {
		return nil, nil, err
	}
	missing := notFound("gem " + name)
	if !plan.Admitted {
		return nil, nil, plan.Unknown(missing)
	}
	pms := slices.Clone(plan.Members)
	slices.SortStableFunc(pms, func(a, b formats.PlannedMember) int {
		return cmp.Or(cmp.Compare(a.Tier, b.Tier), cmp.Compare(a.Position, b.Position))
	})
	if id, ok, err := builtFrom(ctx, rq, name); err != nil {
		return nil, nil, err
	} else if ok {
		// Not in the plan: a member the caller may not read, whose names its versions does not list either.
		pms = slices.DeleteFunc(pms, func(pm formats.PlannedMember) bool { return pm.Member.ID != id })
	}
	var failure, refusal error
	for _, pm := range pms {
		mrq, ok, err := memberRequest(rq, pm.Member.Name)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			continue
		}
		c := &captured{h: http.Header{}}
		err = f.handleInfo(ctx, f.infoRequest(ctx, mrq, name), c)
		switch {
		case err == nil:
			return &vmember{pm: pm, rq: mrq}, c, nil
		case ctx.Err() != nil:
			return nil, nil, err
		case errs.IsMemberMiss(err):
			if refusal == nil && errs.IsRuleRefusal(err) {
				refusal = err
			}
		case errs.IsMemberFailure(err):
			failure = cmp.Or(failure, err)
		default:
			return nil, nil, err
		}
	}
	return nil, nil, cmp.Or(failure, refusal, plan.Unknown(missing))
}

// resolved counts a resolution through the virtual repository by the tier that served it (R-REPO-047) and names the member to a client
// of an endpoint without exposure rules.
func resolved(rq *formats.Request, w http.ResponseWriter, m *vmember) {
	if m == nil {
		rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
		return
	}
	if !rq.Endpoint.Rules {
		w.Header().Set(resolvedFromHeader, m.pm.Member.Name.String())
	}
	source := formats.ResolvedLocal
	if !m.local() {
		source = formats.ResolvedCache
	}
	rq.Host.Resolver().Resolved(rq, source)
}

// handleVirtualInfo is GET and HEAD of info/<name> of a virtual repository (R-GEMS-019): the info of the member the name is served from (owner),
// as that member answers it, its ETag and its MD5 included. The read is decided on the virtual repository first.
func (f *Format) handleVirtualInfo(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := rq.Params.Get(paramName)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	m, c, err := f.owner(ctx, rq, name)
	resolved(rq, w, m)
	if err != nil {
		return err
	}
	h := w.Header()
	for k, vs := range c.h {
		h[k] = vs
	}
	tag := h.Get("ETag")
	code := cmp.Or(c.code, http.StatusOK)
	if code == http.StatusOK && tag != "" && ifNoneMatch(rq.Header.Get("If-None-Match"), tag) {
		h.Del("Content-Length")
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	w.WriteHeader(code)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err = w.Write(c.body.Bytes())
	return err
}

// handleVirtualFile is GET and HEAD of a .gem or a .rz of a virtual repository (R-GEMS-019): the file of the member the gem's name is
// served from (owner), so the file agrees with the line a client read; no other member is asked.
func (f *Format) handleVirtualFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, r names.Full,
	serve func(context.Context, *formats.Request, http.ResponseWriter) error,
) error {
	target := formats.Target{Package: r.Name, Version: r.Version.String(), Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	m, _, err := f.owner(ctx, rq, r.Name)
	resolved(rq, w, m)
	if err != nil {
		return err
	}
	if err := serve(ctx, m.rq, w); err != nil {
		w.Header().Del(resolvedFromHeader)
		return err
	}
	return nil
}

// writeTarget is the request a push and a yank act on (R-GEMS-021, R-REPO-021): the request's own for a local repository, and for a
// virtual repository a request made for its deploy target, decided on the target as a write to it is (Q-ARCH-252). A virtual repository
// without a target answers 405 no_deploy_target, which WriteError words as RubyGems' sentence.
func writeTarget(ctx context.Context, rq *formats.Request) (*formats.Request, error) {
	if rq.Repo.Class != formats.Virtual {
		return rq, nil
	}
	target, err := rq.Host.Resolver().DeployTarget(ctx, rq)
	if err != nil {
		return nil, err
	}
	return rq.WriteTarget(target), nil
}
