package formattest

import (
	"context"
	"slices"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
)

// The Host holds what a request writes and which stored content it is handed to its decisions, as the production host does (formathost's
// requestState.covers and recheck, Q-ARCH-1580; requestState.handsOut, Q-ARCH-149870), so that a handler that stores or answers a file
// nobody was asked about fails in the format's own unit tests. The second holds in every test that serves a route: it is no
// check of a number, since no fixture could name the route that forgets it.

// decisions are the writes and the artifact reads a request was allowed, shared by every request derived from it through its context.
// route and addressed are the route and the repository the request came in on.
type decisions struct {
	route     *formats.Route
	addressed qname.Repo

	mu      sync.Mutex
	allowed []decision
}

type decision struct {
	repo qname.Repo
	kind formats.RequestKind
	t    formats.Target
}

type decisionsKey struct{}

func decisionsOf(rq *formats.Request) *decisions {
	if rq == nil || rq.Request == nil {
		return nil
	}
	d, _ := rq.Context().Value(decisionsKey{}).(*decisions)
	return d
}

func (d *decisions) allow(rq *formats.Request, kind formats.RequestKind, t formats.Target) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.allowed = append(d.allowed, decision{repo: rq.Repo.Name, kind: kind, t: t})
}

// holds reports whether the request was allowed one of the actions on its repository, on a target ok accepts.
func (d *decisions) holds(rq *formats.Request, ok func(formats.Target) bool, actions ...formats.Action) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.ContainsFunc(d.allowed, func(a decision) bool {
		return a.repo == rq.Repo.Name && ok(a.t) && slices.ContainsFunc(actions, func(x formats.Action) bool { return slices.Contains(a.t.Actions, x) })
	})
}

func undecided(what string) error {
	return errs.E(errs.Internal, errs.CodeInternal, what)
}

// mayWrite refuses a write of a request that was allowed none on its repository; annotate is no write decision.
func mayWrite(rq *formats.Request) error {
	if rq == nil {
		return nil
	}
	d := decisionsOf(rq)
	if d == nil {
		return undecided("The request was not prepared by the format dispatcher.")
	}
	if !d.holds(rq, func(formats.Target) bool { return true }, formats.ActionDeploy, formats.ActionOverwrite, formats.ActionDelete, formats.ActionManage) {
		return undecided("The format writes to " + rq.Repo.Name.String() + " and asked for no permission to write there.")
	}
	return nil
}

// checkPaths refuses a commit whose lead or companion has a path the item store refuses (items.checkFilePath, R-ARCH-005): a path no
// request may name. A format that builds such a path from a body refuses it itself, with its own message.
func checkPaths(c formats.Commit) error {
	paths := []formats.Path{c.Path}
	for _, comp := range c.Companions {
		paths = append(paths, comp.Path)
	}
	for _, p := range paths {
		if p.Folder {
			return errs.E(errs.Invalid, errs.CodeInvalidPath, "A file is committed at a path that names a file.")
		}
		if err := formats.CheckPath(p.Path); err != nil {
			return err
		}
	}
	return nil
}

// mayCommit refuses a commit of a request with a path, the lead's or a companion's, that no allowed deploy decision of it covers: one on
// the path, or on the package the format's Classify places the path in.
func (h *Host) mayCommit(rq *formats.Request, c formats.Commit) error {
	if err := mayWrite(rq); err != nil || rq == nil {
		return err
	}
	paths := []formats.Path{c.Path}
	for _, cc := range c.Companions {
		paths = append(paths, cc.Path)
	}
	for _, p := range paths {
		pkg := h.f.Classify(p).Package
		if !decisionsOf(rq).holds(rq, func(t formats.Target) bool {
			return p.Path != "" && t.Path == p.Path || pkg != "" && t.Package == pkg
		}, formats.ActionDeploy) {
			return undecided("The format commits " + p.Path + " and asked for no permission to write it.")
		}
	}
	return nil
}

// mayHandOut refuses the stored content at path of the repository holder to a request on a reading route that is no Download and that
// holds no allowed read of it asked as an artifact, on the holder or on the repository the client addressed: one on the path, or on the
// package the format's Classify places the path in. A context of no request, a document's path and a route that declares that it reads
// content as a document pass.
func (h *Host) mayHandOut(ctx context.Context, holder qname.Repo, path string) error {
	d, _ := ctx.Value(decisionsKey{}).(*decisions)
	if d == nil || !formats.NeedsArtifactRead(d.route, path, h.f.Classify) {
		return nil
	}
	pkg := h.f.Classify(formats.Path{Path: path}).Package
	d.mu.Lock()
	defer d.mu.Unlock()
	if slices.ContainsFunc(d.allowed, func(a decision) bool {
		return a.kind == formats.KindArtifact && (a.repo == holder || a.repo == d.addressed) && (a.t.Path == path || pkg != "" && a.t.Package == pkg)
	}) {
		return nil
	}
	return undecided("The format serves " + path + " and asked for no permission to read it.")
}
