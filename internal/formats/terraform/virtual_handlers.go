package terraform

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
)

// What a client sees of a virtual repository (R-TF-020). Every handler first decides the read on the virtual repository, as on any
// repository (its grants, the endpoint's exposure, its patterns), then the engine plans the request for the package: the members that
// the repository's patterns, the pin rules and namespace claims and the caller's right to read admit, local members first, each in
// member order. The version lists are merged through the engine's merged-metadata cache; a version's download answer, archive or file
// comes from the first member in that order that holds the version, by calling the member's own handler on a request derived for it
// (formats.Request.Member), so that a member answers exactly as it does when addressed and every decision still names the virtual
// repository as the addressed one. The answer names the virtual repository's addresses and the winning member's key: a virtual
// repository holds no key of its own.

// vmember is a member of a plan with the request derived for it.
type vmember struct {
	pm formats.PlannedMember
	rq *formats.Request
}

// planMembers plans the request for the canonical path and returns the members that take part in resolution order (R-REPO-019): the
// local members first, then the remote members, each in member order. A path the repository's patterns or the claims keep away has
// none.
func planMembers(ctx context.Context, rq *formats.Request, p string) ([]vmember, *formats.VirtualPlan, error) {
	cp := formats.Path{Path: p}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, cp, Format{}.Classify(cp))
	if err != nil || !plan.Admitted {
		return nil, plan, err
	}
	all := rq.Repo.Members()
	var locals, remotes []vmember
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
				locals = append(locals, vmember{pm, mrq})
			} else {
				remotes = append(remotes, vmember{pm, mrq})
			}
			break
		}
	}
	return append(locals, remotes...), plan, nil
}

// captured is a member's answer held back, so the virtual repository can answer with its own addresses.
type captured struct {
	header http.Header
	status int
	body   []byte
}

func newCaptured() *captured { return &captured{header: http.Header{}} }

func (c *captured) Header() http.Header { return c.header }

func (c *captured) WriteHeader(code int) {
	if c.status == 0 {
		c.status = code
	}
}

func (c *captured) Write(b []byte) (int, error) {
	c.WriteHeader(http.StatusOK)
	c.body = append(c.body, b...)
	return len(b), nil
}

// walkResult is what a walk over the members found: the member that answered, or the failure and the refusal it met.
type walkResult struct {
	served  *vmember
	failure error
	refusal error
}

// walkMembers asks the members in order and stops at the first that answers: a miss (errs.IsMemberMiss) goes on to the next, and so does
// a failure of a remote member (errs.IsMemberFailure), which is the answer when none serves, since "not found" would be false about a
// version that may exist; any other error ends the request; a member's answer is held back until the walk ends. A walk is a resolution of the virtual
// repository and is counted by the tier that served it (R-REPO-047).
func walkMembers(ctx context.Context, rq *formats.Request, ms []vmember, try func(m vmember) error) (walkResult, error) {
	var res walkResult
	for i := range ms {
		err := try(ms[i])
		switch {
		case err == nil:
			res.served = &ms[i]
			rq.Host.Resolver().Resolved(rq, sourceOf(ms[i]))
			return res, nil
		case ctx.Err() != nil:
			return res, err
		case errs.IsMemberMiss(err):
			if res.refusal == nil && errs.IsRuleRefusal(err) {
				res.refusal = err
			}
		case errors.Is(err, formats.ErrOffline) || errs.IsMemberFailure(err):
			res.failure = cmp.Or(res.failure, err)
		default:
			return res, err
		}
	}
	rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
	return res, nil
}

func sourceOf(m vmember) formats.ResolutionSource {
	if m.pm.Tier == formats.TierLocal {
		return formats.ResolvedLocal
	}
	return formats.ResolvedCache
}

// unserved is the answer of a walk that no member served: a member's failure first, then a refusal of a member's delivery rules, then
// the plan's not-found sentence or the format's own.
func (r walkResult) unserved(plan *formats.VirtualPlan, missing error) error {
	return cmp.Or(r.failure, r.refusal, plan.Unknown(missing))
}

// virtualList answers a merged version list (R-TF-020): the versions of every member that may supply them, newest first, each entry as
// the member that comes first by the source rule wrote it. A partial merge is served uncached and marked partial in Cache-Status
// (R-REPO-020).
func (f Format) virtualList(ctx context.Context, rq *formats.Request, w http.ResponseWriter, p string, missing error) error {
	cp := formats.Path{Path: p}
	m, err := rq.Host.Resolver().Metadata(ctx, rq, cp, f.Classify(cp), "")
	if err != nil {
		return err
	}
	l, _ := mergedListOf(cp)
	es, err := parseList(m.Bytes, l.provider)
	switch {
	case err != nil:
		return err
	case len(es) == 0 && m.Partial:
		return partialError()
	case len(es) == 0:
		return missing
	}
	if m.CacheStatus != "" {
		w.Header().Set("Cache-Status", m.CacheStatus)
	}
	return writeDocument(rq, w, http.StatusOK, m.Bytes)
}

// partialError is the answer of a partial merge that lists no version: a member could not be asked, so "not found" would be wrong.
func partialError() error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable,
		"A remote member of this repository could not be asked, and no other member lists a version. Try again.",
		errs.WithRetryAfter(time.Second), errs.WithHeader("Cache-Status", "detail=partial"))
}

// virtualDownload answers a module version's download (R-TF-020): the first member that answers it, local members first. The location,
// which names the member's archive, is rewritten to the virtual repository's archive address naming that member (archiveLocation), with
// the grant of the request's token, which the virtual repository then serves from that member alone (virtualArchive). A member's answer
// that names anything else is refused, never handed on (Q-TF-100): no member hands an upstream's location to a client.
func (f Format) virtualDownload(ctx context.Context, rq *formats.Request, w http.ResponseWriter, m Module, ver string) error {
	pkg := m.Package()
	ms, plan, err := planMembers(ctx, rq, DownloadPath(pkg, ver))
	if err != nil {
		return err
	}
	var answer *captured
	res, err := walkMembers(ctx, rq, ms, func(vm vmember) error {
		c := newCaptured()
		if err := f.download(ctx, vm.rq, c); err != nil {
			return err
		}
		answer = c
		return nil
	})
	if err != nil {
		return err
	}
	if res.served == nil {
		return res.unserved(plan, errs.NotFoundBecause("the repository holds no version "+ver+" of the module "+m.Display()))
	}
	loc := answer.header.Get("X-Terraform-Get")
	links := rq.Host.Links(res.served.rq)
	typ, dir, own := ownArchive(loc, func(typ string) string { return links.Path(protocolV1 + ArchivePath(pkg, ver, typ)) })
	if !own {
		return errs.E(errs.UpstreamFailed, errs.CodeTerraformModuleSourceRefused, "The member "+res.served.pm.Member.Name.String()+
			" answered "+m.Display()+" "+ver+" with a location outside Quader, which is never handed to a client.")
	}
	addr := archiveLocation(rq.Host.Links(rq).Path(protocolV1+ArchivePath(pkg, ver, typ)), res.served.pm.Member.Name)
	if loc, err = rq.Host.DownloadGrants().URL(rq, addr); err != nil {
		return err
	}
	loc = withDirectory(loc, dir)
	h := w.Header()
	h.Set("X-Terraform-Get", loc)
	h.Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// paramMember is the query parameter of a virtual repository's archive address that names the member whose download answer named the
// archive (Q-TF-87): "<project>/<key>". The grant covers the path alone (R-EP-021), so a holder of the URL may change it; it then names
// another member that the plan admits for the caller, or none.
const paramMember = "qdr_member"

// archiveLocation is the virtual repository's archive address with the member that answered the download.
func archiveLocation(archiveURL string, member qname.Repo) string {
	return archiveURL + "?" + paramMember + "=" + url.QueryEscape(member.String())
}

// ownArchive reports whether a member's location names the member's own archive of the version, of which type, and the subdirectory a
// remote member's answer adds ("//<dir>", Q-TF-60): the address its handler builds (archiveURL of the type, the member's links), with
// whatever query its grant added. Any other location, also one whose path ends as this protocol's archive route does (another Quader's
// archive), is not the member's own.
func ownArchive(loc string, archiveURL func(typ string) string) (typ, dir string, own bool) {
	addr, _, _ := strings.Cut(loc, "?")
	for _, t := range []string{ArchiveTarGz, ArchiveZip} {
		rest, ok := strings.CutPrefix(addr, archiveURL(t))
		if !ok {
			continue
		}
		if rest == "" {
			return t, "", true
		}
		if d, ok := strings.CutPrefix(rest, "//"); ok && validDirectory(d) {
			return t, d, true
		}
	}
	return "", "", false
}

// virtualArchive serves a module archive from the member its address names (Q-TF-87): the member whose download answer named it, through
// that member's own handler, so a remote member serves its cache or fetches from its upstream and never another member's cache stands in
// (H-3049 closed). An address without the member, or naming one the plan does not admit for the caller, is 404: the client asks the
// download answer again.
func (f Format) virtualArchive(ctx context.Context, rq *formats.Request, w http.ResponseWriter, m Module, ver, p string) error {
	ms, plan, err := planMembers(ctx, rq, p)
	if err != nil {
		return err
	}
	vm := memberNamed(ms, rq.URL.Query().Get(paramMember))
	if vm == nil {
		rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
		return plan.Unknown(errs.NotFoundBecause("the repository serves the archive of " + m.Display() + " " + ver +
			" only at the address its download answer names"))
	}
	rq.Host.Resolver().Resolved(rq, sourceOf(*vm))
	return f.archive(ctx, vm.rq, w)
}

// memberNamed is the member of a plan whose name is name ("<project>/<key>"); nil for none.
func memberNamed(ms []vmember, name string) *vmember {
	for i := range ms {
		if name != "" && ms[i].pm.Member.Name.String() == name {
			return &ms[i]
		}
	}
	return nil
}

// localWinner is the first local member that holds a provider version: its download answer, SHA256SUMS, signature and key are the
// version's on the virtual repository (R-TF-020). The registry protocol serves a local member's providers; a remote member's keep their
// upstream's host and are served through the network mirror.
func localWinner(ctx context.Context, ms []vmember, pkg, ver string) (*vmember, providerAttributes, error) {
	for i := range ms {
		if ms[i].pm.Tier != formats.TierLocal {
			continue
		}
		a, found, err := storedProvider(ctx, ms[i].rq, pkg, ver)
		if err != nil {
			return nil, providerAttributes{}, err
		}
		if found {
			return &ms[i], a, nil
		}
	}
	return nil, providerAttributes{}, nil
}

// virtualProviderDownload answers a provider version's download (R-TF-020): the winning member's answer, with its key, and the three URLs
// rewritten to the virtual repository's addresses with the grant of the request's token.
func (f Format) virtualProviderDownload(ctx context.Context, rq *formats.Request, w http.ResponseWriter, pr Provider, ver string) error {
	pkg := pr.Package()
	ms, plan, err := planMembers(ctx, rq, ProviderVersionsPath(pkg))
	if err != nil {
		return err
	}
	win, _, err := localWinner(ctx, ms, pkg, ver)
	if err != nil {
		return err
	}
	if win == nil {
		rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
		return plan.Unknown(errs.NotFoundBecause("the repository holds no version " + ver + " of the provider " + pr.Display()))
	}
	c := newCaptured()
	if err := f.providerDownload(ctx, win.rq, c); err != nil {
		return err
	}
	rq.Host.Resolver().Resolved(rq, formats.ResolvedLocal)
	var d providerDownloadJSON
	if err := json.Unmarshal(c.body, &d); err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "terraform: a member's download answer does not decode", errs.WithCause(err))
	}
	for _, u := range []*string{&d.DownloadURL, &d.ShasumsURL, &d.ShasumsSignatureURL} {
		if *u, err = virtualFileURL(rq, pkg, ver, *u); err != nil {
			return err
		}
	}
	body, err := marshalProviderDoc(d)
	if err != nil {
		return err
	}
	return writeDocument(rq, w, http.StatusOK, body)
}

// virtualFileURL is the virtual repository's address of the file a member's URL names, with the grant of the request's token.
func virtualFileURL(rq *formats.Request, pkg, ver, memberURL string) (string, error) {
	u, err := url.Parse(memberURL)
	if err != nil {
		return "", errs.E(errs.Internal, errs.CodeInternal, "terraform: a member's file URL does not parse", errs.WithCause(err))
	}
	return rq.Host.DownloadGrants().URL(rq, rq.Host.Links(rq).Path(protocolV1+ProviderFilePath(pkg, ver, path.Base(u.Path))))
}

// virtualProviderFile serves a zip, SHA256SUMS or a signature of a provider version from the winning member (R-TF-020).
func (f Format) virtualProviderFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, pr Provider, ver, file string) error {
	pkg := pr.Package()
	ms, plan, err := planMembers(ctx, rq, ProviderVersionsPath(pkg))
	if err != nil {
		return err
	}
	win, _, err := localWinner(ctx, ms, pkg, ver)
	if err != nil {
		return err
	}
	if win == nil {
		rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
		return plan.Unknown(errs.NotFoundBecause("the repository holds no " + file + " of " + pr.Display() + " " + ver))
	}
	rq.Host.Resolver().Resolved(rq, formats.ResolvedLocal)
	return f.serveProviderFile(ctx, win.rq, w)
}
