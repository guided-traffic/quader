package cran

import (
	"cmp"
	"context"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
)

// handleVirtualFile answers GET and HEAD of a package file of a virtual repository at any of its addresses, a contrib directory, Archive/
// or a remote's Path (R-CRAN-020, Q-CRAN-83), after the read of the virtual repository's path: of the members of the name's plan (its
// claims, pin rules and patterns, the caller's read on each), the member whose index of the directory lists the name first, so that the
// file is the one its index entry describes, then the others in the resolution order, so that a later member's version stays reachable by
// its path (R-CRAN-020). A miss goes on to the next member, and so does a failure of a remote member, which is the answer when none serves it
// (R-REPO-019 step 7); any other error ends the request.
func (f *Format) handleVirtualFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, loc location) error {
	missing := notServed(rq.Path.Path)
	plan, err := rq.Host.Resolver().Plan(ctx, rq, rq.Path, f.Classify(rq.Path))
	if err != nil {
		return err
	}
	if !plan.Admitted || loc.name == "" {
		rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
		return plan.Unknown(missing)
	}
	ms, err := members(rq, plan)
	if err != nil {
		return err
	}
	for i, m := range ms {
		if !m.restricted() {
			continue
		}
		// A file is read from a remote's cache with the member's own request: the cache view of its lists is for documents.
		if ms[i].mrq, _, err = memberRequest(rq, m.pm.Member.Name); err != nil {
			return err
		}
	}
	if at, err := f.listedBy(ctx, ms, loc.dir, loc.name); err != nil {
		return err
	} else if at > 0 {
		ms = append(append([]*vmember{ms[at]}, ms[:at]...), ms[at+1:]...)
	}
	var failure, refusal error
	for _, m := range ms {
		err := f.serveMemberFile(ctx, rq, w, m, loc)
		switch {
		case err == nil:
			return nil
		case ctx.Err() != nil:
			return err
		case errs.IsMemberMiss(err):
			if refusal == nil && errs.IsRuleRefusal(err) {
				refusal = err
			}
		case errs.IsMemberFailure(err):
			failure = cmp.Or(failure, err)
		default:
			return err
		}
	}
	rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
	return cmp.Or(failure, refusal, plan.Unknown(missing))
}

// listedBy is the place of the first member whose index of the directory lists the name as the virtual repository's index takes it: a
// local's files, a remote's upstream index or what it stores, what it stores alone for a caller who may not fill it; -1 for none. A
// remote member whose index cannot be read lists nothing here; its failure is met when the walk asks it for the file.
func (f *Format) listedBy(ctx context.Context, ms []*vmember, dir contribDir, name string) (int, error) {
	if len(ms) == 0 {
		return -1, nil
	}
	st, err := hostPort(ms[0].mrq.Host)
	if err != nil {
		return -1, err
	}
	for i, m := range ms {
		if !m.local() && !m.restricted() {
			ok, err := f.upstreamLists(ctx, m, dir, name)
			if err != nil {
				return -1, err
			}
			if ok {
				return i, nil
			}
		}
		fs, err := st.NameFiles(ctx, m.pm.Member.ID, dir.String(), name)
		if err != nil {
			return -1, err
		}
		if slices.ContainsFunc(fs, func(r rows.File) bool { return m.files.admits(r.Name, r.Version) }) {
			return i, nil
		}
	}
	return -1, nil
}

// upstreamLists reports whether a remote member's stored upstream index of the directory lists a version of the name its request's view
// admits. An index the remote has not or cannot read lists none.
func (f *Format) upstreamLists(ctx context.Context, m *vmember, dir contribDir, name string) (bool, error) {
	x, _, err := f.upstreamIndexOf(ctx, m.mrq, dir)
	switch {
	case err != nil && ctx.Err() == nil && (errs.IsMemberFailure(err) || noneStored(err) == nil):
		return false, nil
	case err != nil:
		return false, err
	}
	return x.lists(name) && slices.ContainsFunc(x.entries, func(e upstreamEntry) bool {
		return e.name == name && m.files.admits(e.name, e.version)
	}), nil
}

// serveMemberFile serves the file from one member, named to a client of an endpoint without exposure rules (R-REPO-019): a local's item;
// a remote's stored item for a caller who may not fill it; else the remote's file through its engine, which fetches it from where its
// gate finds it (R-CRAN-015, Q-CRAN-65). A member that does not hold it answers the miss of every member.
func (f *Format) serveMemberFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, m *vmember, loc location) error {
	if !rq.Endpoint.Rules {
		w.Header().Set(resolvedFromHeader, m.pm.Member.Name.String())
	}
	err := f.memberFile(ctx, rq, w, m, loc)
	if err != nil {
		w.Header().Del(resolvedFromHeader)
	}
	return err
}

func (f *Format) memberFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, m *vmember, loc location) error {
	h := rq.Host
	p := formats.Path{Path: loc.dir.String() + "/" + loc.file}
	switch {
	case m.local():
		it, found, err := f.localFile(ctx, m, loc)
		if err != nil || !found {
			return cmp.Or(err, notServed(rq.Path.Path))
		}
		h.Resolver().Resolved(rq, formats.ResolvedLocal)
		return h.Items().Serve(ctx, m.mrq, fileWriter{ResponseWriter: w}, it, formats.ServeStored)
	case m.restricted():
		it, found, err := h.Remote().Cached(ctx, m.mrq, p)
		if err != nil || !found || it.Folder {
			return cmp.Or(err, notServed(rq.Path.Path))
		}
		if err := h.Remote().Gate(ctx, m.mrq, p); err != nil {
			return err
		}
		h.Resolver().Resolved(rq, formats.ResolvedCache)
		return h.Items().Serve(ctx, m.mrq, fileWriter{ResponseWriter: w}, it, formats.ServeStored)
	}
	_, stored, err := h.Remote().Cached(ctx, m.mrq, p)
	if err != nil {
		return err
	}
	if err := f.handleRemoteFile(ctx, m.mrq, w, loc); err != nil {
		return err
	}
	source := formats.ResolvedUpstream
	if stored {
		source = formats.ResolvedCache
	}
	h.Resolver().Resolved(rq, source)
	return nil
}

// localFile is a local member's item of the file the location names (R-CRAN-002, R-CRAN-009): a package file of a contrib directory, or
// below Archive/ a source package that is not the newest of its name its request's view admits. A local holds no file below a Path.
func (f *Format) localFile(ctx context.Context, m *vmember, loc location) (formats.Item, bool, error) {
	items := m.mrq.Host.Items()
	switch loc.kind {
	case kindFile:
		it, found, err := items.Stat(ctx, m.pm.Member, formats.Path{Path: loc.dir.String() + "/" + loc.file})
		return it, found && !it.Folder && m.files.admits(loc.name, loc.version), err
	case kindArchived:
	default:
		return formats.Item{}, false, nil
	}
	st, err := hostPort(m.mrq.Host)
	if err != nil {
		return formats.Item{}, false, err
	}
	fs, err := st.NameFiles(ctx, m.pm.Member.ID, dirSources, loc.name)
	if err != nil {
		return formats.Item{}, false, err
	}
	fs = m.files.keep(fs) // the newest is the newest the view admits, as the member's archive.rds lists it (R-CRAN-026)
	var best newest
	held := false
	for i := range fs {
		best.offer(&fs[i])
		held = held || fs[i].File == loc.file
	}
	if !held || best.best.File == loc.file {
		return formats.Item{}, false, nil
	}
	it, found, err := items.Stat(ctx, m.pm.Member, formats.Path{Path: dirSources + "/" + loc.file})
	return it, found && !it.Folder, err
}
