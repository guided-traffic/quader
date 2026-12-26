package ansible

import (
	"cmp"
	"context"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
)

// The route ansible.version.docs, GET v3/collections/{ns}/{name}/versions/{version}/docs-blob/ (R-ANS-035): the documentation of a version
// in the Galaxy's shape. A local repository renders it from its rows, a virtual repository from the member that holds the version (R-ANS-041),
// a remote repository serves the upstream's document as a stored metadata document (handlers_remote_docs.go). Every one of them asks the
// wiki check before it reads a row or a stored document (R-ANS-037) and answers an absent resource when the check says no.

func init() {
	registerHandler(formats.Local, routeDocs, func(f *Format) formats.HandlerFunc { return f.counted(f.handleDocs) })
	registerHandler(formats.Virtual, routeDocs, func(f *Format) formats.HandlerFunc { return f.counted(f.virtualDocs) })
}

// counted counts the outcome of a handler of the route in quader_ansible_docs_read_total (R-ANS-045).
func (f *Format) counted(h formats.HandlerFunc) formats.HandlerFunc {
	return func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
		err := h(ctx, rq, w)
		f.countRead(rq.Host, err)
		return err
	}
}

func errNoDocs(name, ver string) error {
	return errs.NotFoundBecause("the collection " + name + " " + ver + " has no documentation in this repository")
}

// docsTarget is the target of the wiki check and of the read decision of a version's documentation.
func docsTarget(ns, name, ver string) formats.Target {
	return formats.Target{Package: ns + "." + name, Version: ver, Path: DocsDocumentPath(ns, name, ver), Actions: []formats.Action{formats.ActionRead}}
}

// handleDocs is the local class: the document is rendered from the rows of the data port (serveDocs, docs_build.go), with the fragments of
// other collections the repository holds (docs_fragments.go).
func (f *Format) handleDocs(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, err := collectionOf(rq)
	if err != nil {
		return err
	}
	ver, err := versionOf(rq, name)
	if err != nil {
		return err
	}
	ns, n := split(name)
	t := docsTarget(ns, n, ver)
	if err := rq.Host.Authorize(ctx, rq, t); err != nil {
		return err
	}
	if !wikiReadable(ctx, rq, t) {
		return errNoVersion(name, ver)
	}
	st, err := storeOf(rq.Host.FormatData(ID))
	if err != nil {
		return err
	}
	repoID := rq.RepoRef().ID
	src := withFragments(rowDocs(st, repoID, name, ver), st, repoID, name, ver, func(context.Context, string) ([][]fragmentPlace, error) {
		return [][]fragmentPlace{{placeOf(ctx, rq, rq)}}, nil
	})
	return f.serveDocs(ctx, rq, w, name, ver, src)
}

// virtualDocs serves the documentation of the member the version comes from: the first member of the plan that holds it (R-ANS-041). A
// member that holds the version and has no documentation ends the walk, for a later member may hold other bytes under the number
// (Q-ANS-5391); a member whose wiki the caller may not read is passed (R-ANS-037). The walk is the format's own and not the merged-metadata
// cache: the wiki check depends on the caller, and a document cached for one caller must not reach another.
func (f *Format) virtualDocs(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	ns, n, err := collectionParams(rq)
	if err != nil {
		return err
	}
	ver := rq.Params.Get(paramVersion)
	name := ns + "." + n
	if !versionValid(ver) {
		return errNoSuchVersion()
	}
	t := docsTarget(ns, n, ver)
	if err := rq.Host.Authorize(ctx, rq, t); err != nil {
		return err
	}
	if !wikiReadable(ctx, rq, t) {
		return errNoSuchVersion()
	}
	p := formats.Path{Path: DocsDocumentPath(ns, n, ver)}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, p, f.Classify(p))
	if err != nil {
		return err
	}
	if !plan.Admitted {
		return errNoSuchVersion()
	}
	members := docsMembers(rq, plan, name, ver)
	for i, pm := range members {
		mrq, err := memberRequest(rq, pm.Member.Name)
		if err != nil {
			return err
		}
		if !wikiReadable(ctx, mrq, t) {
			continue // as a member the caller may not read (R-AUTHZ-034)
		}
		src, found, err := f.memberDocs(ctx, rq, mrq, pm, ns, n, ver)
		if err != nil {
			return err
		}
		if found {
			return f.serveDocs(ctx, rq, w, name, ver, src)
		}
		if i == len(members)-1 {
			break // nobody is left whose documentation the version's holder would keep out
		}
		if held, err := memberHolds(ctx, mrq, pm, ns, n, ver); err != nil {
			return err
		} else if held {
			break
		}
	}
	return errNoDocs(name, ver)
}

// docsMembers are the members that may hold the version, tried by tier and then by position, as the first match of R-ANS-022 is: a local
// member before a remote one. A remote member whose delivery rules refuse the version serves neither its document nor its archive, so it is
// passed (R-CUR-003).
func docsMembers(rq *formats.Request, plan *formats.VirtualPlan, name, ver string) []formats.PlannedMember {
	members := slices.DeleteFunc(slices.Clone(plan.Members), func(pm formats.PlannedMember) bool {
		set := memberDelivery(rq, pm.Member.Name)
		return set != nil && !set.Decide(name, ver).Delivered
	})
	slices.SortStableFunc(members, func(a, b formats.PlannedMember) int {
		return cmp.Or(cmp.Compare(a.Tier, b.Tier), cmp.Compare(a.Position, b.Position))
	})
	return members
}

// memberDocs finds the documentation of a version in one member without reading it: the rows of a local one, the stored document of a
// remote one through the engine. A remote member the caller may not fill has what it has stored and is asked for nothing else (R-AUTHZ-008).
// rq is the request of the virtual repository, whose members the fragments of other collections come from (R-ANS-063).
func (f *Format) memberDocs(ctx context.Context, rq, mrq *formats.Request, pm formats.PlannedMember, ns, n, ver string) (docsSource, bool, error) {
	name := ns + "." + n
	switch pm.Member.Class {
	case formats.Local:
		st, err := storeOf(mrq.Host.FormatData(ID))
		if err != nil {
			return docsSource{}, false, err
		}
		state, err := st.DocState(ctx, pm.Member.ID, name, ver)
		src := withFragments(rowDocs(st, pm.Member.ID, name, ver), st, pm.Member.ID, name, ver, f.memberPlaces(rq, pm.Member))
		return src, state.State == rows.DocAvailable, err
	case formats.Remote:
		if !pm.MayFill {
			if e, err := mrq.Host.Remote().EntryState(ctx, mrq, formats.Path{Path: DocsDocumentPath(ns, n, ver)}); err != nil || !e.Stored {
				return docsSource{}, false, err
			}
		}
		doc, found, err := f.remoteDocDocument(ctx, mrq, ns, n, ver)
		if err != nil || !found {
			return docsSource{}, false, err
		}
		return storedDocs(mrq, doc), true, nil
	}
	return docsSource{}, false, nil
}

// memberHolds reports whether the member serves the version document, and so the version: a local one by its row, a remote one by the
// document the engine has or, for a caller who may fill the cache, fetches (R-AUTHZ-008).
func memberHolds(ctx context.Context, mrq *formats.Request, pm formats.PlannedMember, ns, n, ver string) (bool, error) {
	switch pm.Member.Class {
	case formats.Local:
		st, err := storeOf(mrq.Host.FormatData(ID))
		if err != nil {
			return false, err
		}
		_, held, err := st.Version(ctx, pm.Member.ID, ns+"."+n, ver)
		return held, err
	case formats.Remote:
		path := VersionDocumentPath(ns, n, ver)
		if !pm.MayFill {
			e, err := mrq.Host.Remote().EntryState(ctx, mrq, formats.Path{Path: path})
			return e.Stored, err
		}
		_, err := storedDocument(ctx, mrq, path, documentVariant)
		if errs.KindOf(err) == errs.NotFound {
			return false, nil
		}
		return err == nil, err
	}
	return false, nil
}
