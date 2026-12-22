package formathost

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/proxy"
)

// versionsListed records what a document a fill stored says of the versions the upstream offers (repositories-and-proxy.md R-REPO-079,
// Q-REPO-620): a held version the document leaves out is marked as no longer offered, one it names again loses its mark. It runs in the
// fill's transaction, after the entry took the document, for a format whose remote adapter is a [formats.VersionLister]; it makes no
// request of its own.
func (a *adapter) versionsListed(ctx context.Context, tx meta.Tx, d proxy.StoredDocument) error {
	vl := a.caps.Versions
	if vl == nil {
		return nil
	}
	prepared, _ := d.Data.(formats.Prepared)
	l, ok := vl.ListedVersions(formats.Path{Path: d.Path}, d.Variant, prepared.Data)
	if !ok {
		return nil
	}
	_, _, err := packages.RecordUpstreamListing(ctx, tx, a.ref.ID, upstreamListing(l))
	return err
}

func upstreamListing(l formats.VersionListing) packages.UpstreamListing {
	out := packages.UpstreamListing{Partial: l.Partial, Every: l.Every, Packages: make([]packages.UpstreamPackage, len(l.Packages))}
	for i, p := range l.Packages {
		out.Packages[i] = packages.UpstreamPackage{Name: p.Name, Versions: p.Versions, Covers: p.Covers}
	}
	return out
}

var _ proxy.DeletionHook = (*adapter)(nil)

// DeletesVersions implements [proxy.DeletionHook]: the format names what the document took with it, versions or single revisions.
func (a *adapter) DeletesVersions(path, variant string, stored bool) bool {
	_, _, ok := a.deleted(path, variant, stored)
	return ok || a.deletesRevisions(path, variant)
}

// DocumentDeleted implements [proxy.DeletionHook]: the upstream answered 404 or 410 for a document, and the held versions it took with it
// (one version, or every version of its package) are marked as no longer offered (R-REPO-079), and the single revisions it took with it
// where the format's versions have them (Q-REPO-727).
func (a *adapter) DocumentDeleted(ctx context.Context, tx meta.Tx, path, variant string, stored bool) error {
	if pkg, version, ok := a.deleted(path, variant, stored); ok {
		if _, err := packages.RecordUpstreamDeleted(ctx, tx, a.ref.ID, pkg, version); err != nil {
			return err
		}
	}
	if !a.deletesRevisions(path, variant) {
		return nil
	}
	return a.caps.Revisions.RevisionsDeleted(ctx, tx, formats.DeletionEvent{
		Repo: a.ref, Path: formats.Path{Path: path}, Variant: variant, Data: a.data,
	})
}

// deletesRevisions asks the format whether a deleted document took single revisions with it ([formats.RevisionDeletion]).
func (a *adapter) deletesRevisions(path, variant string) bool {
	return a.caps.Revisions != nil && a.caps.Revisions.DeletesRevisions(formats.Path{Path: path}, variant)
}

// deleted asks the format what a deleted document took with it: a document the cache held asks [formats.StoredDeletion] where the format
// has one (Q-REPO-661), any other its [formats.VersionLister].
func (a *adapter) deleted(path, variant string, stored bool) (string, string, bool) {
	p := formats.Path{Path: path}
	if stored && a.caps.StoredDeletion != nil {
		return a.caps.StoredDeletion.DeletedStoredVersions(p, variant)
	}
	if a.caps.Versions == nil {
		return "", "", false
	}
	return a.caps.Versions.DeletedVersions(p, variant)
}
