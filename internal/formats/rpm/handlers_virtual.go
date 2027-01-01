package rpm

import (
	"context"
	"net/http"
	"slices"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
)

// What a client sees of a virtual repository besides its generated metadata (R-RPM-014, R-RPM-019): the package files by the member
// paths its merged primary names and by their own path, and any other file from the first member that has it.

// resolvedFromHeader names the member that served a package file (R-REPO-019); an endpoint with exposure rules sends none (R-EP-018).
const resolvedFromHeader = "Quader-Resolved-From"

// memberActive reports whether a member takes part in resolution: enabled and not being deleted. It reads the member's fields, not its
// type, because a format reaches the core only through the host (R-ARCH-008).
func memberActive(disabled bool, lifecycle string) bool { return !disabled && lifecycle == "active" }

// virtualGate is the gate of a virtual repository's merged metadata (R-RPM-019, Q-RPM-67): its repomd.xml, its signature and its files
// list the packages of every member, one merge for every caller, so reading them needs read without package restriction on every active
// member. A caller who lacks it on a member gets 403 rpm_members_unreadable; an anonymous one is asked to authenticate (401, R-AUTHZ-009
// rule 6). It runs after the read on the virtual repository itself.
func (f *Format) virtualGate(ctx context.Context, rq *formats.Request) error {
	for _, m := range rq.Repo.Members() {
		if !memberActive(m.Disabled, string(m.Lifecycle)) {
			continue
		}
		mrq, err := rq.Member(&m)
		if err != nil {
			return err
		}
		err = rq.Host.Authorize(ctx, mrq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}})
		if err == nil {
			continue
		}
		if e, ok := errs.As(err); ok && (e.Kind == errs.Forbidden || e.Kind == errs.NotFound) {
			return errs.E(errs.Forbidden, errs.CodeRPMMembersUnreadable,
				"The metadata of this repository merge its members, so reading them needs read without package restriction on every member.")
		}
		return err
	}
	return nil
}

// handleVirtualPackage is GET of a package file by its own path on a virtual repository: a client with metadata from elsewhere asks for
// it, and the artifact tiers of R-REPO-019 step 6 resolve it among the members: the local ones in order, the caches of the remote ones,
// then their upstreams for a caller who may fill them.
//
// On an endpoint with exposure rules the read is decided on the name and the version with its epoch of every active member that holds the
// path, as the endpoint's metadata decide it (R-RPM-029): the epoch is no part of a file name.
func (f *Format) handleVirtualPackage(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	info := f.Classify(rq.Path)
	target := formats.Target{Package: info.Package, Version: info.Version, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	var held []rows.PathVersion
	if rq.Endpoint.Exposure != nil && info.Package != "" {
		var err error
		if held, err = membersVersions(ctx, rq, rq.Path.Path); err != nil {
			return err
		}
	}
	if err := authorizeHeld(ctx, rq, target, held); err != nil {
		return err
	}
	if err := rq.Host.Resolver().Artifact(ctx, rq, rq.Path, info, immutableWriter{ResponseWriter: w}); err != nil {
		return err
	}
	probeFile(ctx, rq, rq.Path, info)
	return nil
}

// probeFile tells the host of a HEAD of a package file (R-REPO-065): through a virtual repository the host finds the member that serves
// it; by a member path it is that member's probe.
func probeFile(ctx context.Context, rq *formats.Request, p formats.Path, info formats.PathInfo) {
	if rq.Method == http.MethodHead && info.Package != "" {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: info.Package, Version: info.Version, Files: []formats.Path{p}})
	}
}

// handleMember is GET of <root>/members/<member tag>/<href> (R-RPM-019, Q-RPM-66): the package file <root>/<href> of one member, the one
// whose entry the client read. The member must be an active member of the virtual repository (404 otherwise) and take part for the
// package: the virtual repository's patterns, pin rules and claims, the caller's read on the member for the coordinate and, for a remote
// member, the cache-fill check decide as for any request through the repository (R-REPO-019, R-AUTHZ-009); a file the caller may
// neither read from a cache nor fill is a 404. A remote takes such a path as one of its upstream, another Quader's virtual repository
// (R-RPM-015).
func (f *Format) handleMember(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if rq.Repo.Class == formats.Remote {
		return f.serveRemote(ctx, rq, w)
	}
	rp, ok := parsePath(rq.Path.Path)
	if rq.Repo.Class != formats.Virtual || !ok || rp.kind != kindMember || !rp.isPackage() {
		return errNoSuchFile()
	}
	mrq, err := formats.MemberByTag(rq, rp.member)
	if err != nil || mrq == nil {
		return cmpErr(err, errNoSuchFile())
	}
	mp := formats.Path{Path: rp.rest}
	info := f.Classify(mp)
	target := formats.Target{Package: info.Package, Version: info.Version, Path: rp.rest, Actions: []formats.Action{formats.ActionRead}}
	var held []rows.PathVersion
	if info.Package != "" {
		if held, err = memberVersions(ctx, mrq, rp.rest); err != nil {
			return err
		}
	}
	if err := authorizeHeld(ctx, rq, target, held); err != nil {
		return err
	}
	pm, err := plannedMember(ctx, rq, mp, info, mrq.RepoRef().ID)
	if err != nil || pm == nil {
		return cmpErr(err, errNoSuchFile())
	}
	if !rq.Endpoint.Rules {
		w.Header().Set(resolvedFromHeader, mrq.Repo.Name.Key)
	}
	out := immutableWriter{ResponseWriter: w}
	if pm.Tier == formats.TierLocal {
		it, found, err := rq.Host.Items().Stat(ctx, pm.Member, mp)
		if err != nil {
			return err
		}
		if !found || it.Folder {
			w.Header().Del(resolvedFromHeader)
			return errNoSuchFile()
		}
		return rq.Host.Items().Serve(ctx, mrq, out, it, formats.ServeStored)
	}
	if pm.MayFill {
		if err := rq.Host.Remote().Artifact(ctx, mrq, mp, formats.Digests{}, out); err != nil {
			return err
		}
		probeFile(ctx, mrq, mp, info)
		return nil
	}
	it, ok, err := rq.Host.Remote().Cached(ctx, mrq, mp)
	if err != nil {
		return err
	}
	if !ok {
		w.Header().Del(resolvedFromHeader)
		return cmpErr(formats.UndeliveredUnstored(ctx, mrq, mp, info), errNoSuchFile())
	}
	if err := rq.Host.Remote().Gate(ctx, mrq, mp); err != nil {
		return err
	}
	return rq.Host.Items().Serve(ctx, mrq, out, it, formats.ServeStored)
}

// authorizeHeld decides the read of a package file on the version with its epoch that a row of its file name's package gives
// (R-RPM-029); without such a row, on the version of the file name. On an endpoint with exposure rules every other row of the path is
// decided as well, one of another name included: the file is served when the endpoint exposes each, as [Format.Unexposed] decides it.
func authorizeHeld(ctx context.Context, rq *formats.Request, target formats.Target, held []rows.PathVersion) error {
	own := slices.IndexFunc(held, func(v rows.PathVersion) bool { return v.Name == target.Package })
	if own >= 0 {
		target.Version = held[own].EVR
	}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil || rq.Endpoint.Exposure == nil {
		return err
	}
	for i, v := range held {
		if i == own {
			continue
		}
		target.Package, target.Version = v.Name, v.EVR
		if err := rq.Host.Authorize(ctx, rq, target); err != nil {
			return err
		}
	}
	return nil
}

// memberVersions are the names and the <EVR>s, with their epochs, a member's rows give the package file at a path: a local member's package
// row, a remote member's parsed rows, one per root that names the path (R-RPM-016), or the version of the package the remote stores there
// while its lists name the path no longer (Q-RPM-114800). None when the member holds neither.
func memberVersions(ctx context.Context, mrq *formats.Request, p string) ([]rows.PathVersion, error) {
	st, err := hostPort(mrq.Host)
	if err != nil {
		return nil, err
	}
	return st.PathVersions(ctx, mrq.RepoRef().ID, []string{p})
}

// membersVersions are what the active members' rows give the package file at a path, each once, in the members' order.
func membersVersions(ctx context.Context, rq *formats.Request, p string) ([]rows.PathVersion, error) {
	var out []rows.PathVersion
	for _, m := range rq.Repo.Members() {
		if !memberActive(m.Disabled, string(m.Lifecycle)) {
			continue
		}
		mrq, err := rq.Member(&m)
		if err != nil {
			return nil, err
		}
		vs, err := memberVersions(ctx, mrq, p)
		if err != nil {
			return nil, err
		}
		for _, v := range vs {
			if !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
	}
	return out, nil
}

// plannedMember is the member of the plan of R-REPO-019 steps 1 to 5 with the row ID, nil when it does not take part for the path.
func plannedMember(ctx context.Context, rq *formats.Request, p formats.Path, info formats.PathInfo, id int64) (*formats.PlannedMember, error) {
	plan, err := rq.Host.Resolver().Plan(ctx, rq, p, info)
	if err != nil || !plan.Admitted {
		return nil, err
	}
	for i := range plan.Members {
		if plan.Members[i].Member.ID == id {
			return &plan.Members[i], nil
		}
	}
	return nil, nil
}

func cmpErr(err, otherwise error) error {
	if err != nil {
		return err
	}
	return otherwise
}

// errNoSuchFile is the 404 of a member path that names no package the virtual repository serves.
func errNoSuchFile() error {
	return errs.E(errs.NotFound, errs.CodeRPMNotFound, "The virtual repository serves no such package file.")
}

// serveVirtualFile is GET of any other file and of an attached document on a virtual repository (R-RPM-014): the first member that has
// it answers, local members first, then the remote members' upstreams through their periods.
func (f *Format) serveVirtualFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, media string) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	m, err := rq.Host.Resolver().Metadata(ctx, rq, rq.Path, f.Classify(rq.Path), "")
	if err != nil {
		return err
	}
	body := m.Bytes
	if rp, ok := parsePath(rq.Path.Path); ok && rp.kind == kindOther {
		if body, err = treeFileBytes(rp.file, body); err != nil {
			return err
		}
	}
	h := w.Header()
	h.Set("Content-Type", media)
	h.Set("Cache-Control", cacheRevalidate)
	if m.CacheStatus != "" {
		h.Set("Cache-Status", m.CacheStatus)
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	return nil
}
