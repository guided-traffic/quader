package testformat

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// The defects of a read of a virtual repository that plans its members itself, each of which fails check 21 alone (bastion.md R-BAS-086).
const (
	// DecidesLatePlanned lets the tarball a virtual repository serves from a planned member ask a decision after its status line, and no
	// tarball of a local or a remote repository.
	DecidesLatePlanned Defect = "decides-late-planned"
	// PlansWithoutThePackage lets a virtual repository's tarball plan its members at a path in no package: a reader of the package alone,
	// whose read the answer is decided for, gets a 404 where a reader of the repository gets the file.
	PlansWithoutThePackage Defect = "plans-without-the-package"
)

// plannedTarball serves a tarball of a virtual repository from the first member of its plan that holds it (R-REPO-019).
func (f Format) plannedTarball(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	p := rq.Path
	info := f.Classify(p)
	if f.has(string(PlansWithoutThePackage)) {
		info = formats.PathInfo{Kind: info.Kind}
	}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, p, info)
	if err != nil {
		return err
	}
	for _, pm := range plan.Members {
		it, ok, err := rq.Host.Items().Stat(ctx, pm.Member, p)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		err = rq.Host.Items().Serve(ctx, rq, w, it, formats.ServeStored)
		if err == nil && f.has(string(DecidesLatePlanned)) {
			_ = rq.Host.WikiReadable(ctx, rq, f.documentTarget(f.Classify(p).Package, formats.ActionRead))
		}
		return err
	}
	return plan.Unknown(errs.NotFoundBecause("no member of the repository holds a file at the path"))
}
