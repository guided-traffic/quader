package formats

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
)

// AuthorizeMark decides a change of a mark of the version v, its yank, its retraction, its deprecation or its listing, beside the action
// the write has decided on the coordinate of t. A version of the repository's own takes that action alone. A copy of an upstream's version
// ([VersionRow.Upstream]) takes manage too, since its marks say something of the upstream's version to every client
// (repositories-and-proxy.md Q-REPO-233980); a caller without it is told so. Every write of a mark in a format that declares
// catalog.Facts.VersionsFixed asks it in its transaction, under the package's lock and before it stores the mark: only the row read there
// says whether the version is a copy. The kit's check 9 holds it.
func AuthorizeMark(ctx context.Context, rq *Request, t Target, v VersionRow) error {
	if !v.Upstream {
		return nil
	}
	t.Actions = []Action{ActionManage}
	err := rq.Host.Authorize(ctx, rq, t)
	if e, ok := errs.As(err); ok && e.Kind == errs.Forbidden && e.Code == errs.CodeForbidden {
		told := *e // it keeps the decision's reason for the request record
		told.Detail = "The version " + v.DisplayVersion + " of " + t.Package +
			" is a copy of an upstream's version, and changing its marks takes the right to manage. " + e.Detail
		return &told
	}
	return err
}

// LiveVersion is the row of the version, in its normalized form, among a package's live versions; ok is false when none is it.
func LiveVersion(live []VersionRow, version string) (row VersionRow, ok bool) {
	for _, v := range live {
		if v.Version == version {
			return v, true
		}
	}
	return VersionRow{}, false
}
