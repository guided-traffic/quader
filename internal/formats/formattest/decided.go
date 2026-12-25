package formattest

import (
	"slices"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
)

// The Host holds a request's writes to its decisions as the production host does (formathost's requestState.covers and recheck,
// Q-ARCH-1580), so that a handler that stores a file nobody was asked about fails in the format's own unit tests.

// decisions are the writes a request was allowed, shared by every request derived from it through its context.
type decisions struct {
	mu      sync.Mutex
	allowed []decision
}

type decision struct {
	repo qname.Repo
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

func (d *decisions) allow(rq *formats.Request, t formats.Target) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.allowed = append(d.allowed, decision{repo: rq.Repo.Name, t: t})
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
