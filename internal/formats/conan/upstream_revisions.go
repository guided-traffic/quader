package conan

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// The revisions an upstream no longer lists (repositories-and-proxy.md R-REPO-079, formats/conan.md Q-CONAN-79): a remote's recipe or
// package revision carries the fact on its row, learned from what the remote fetches anyway and never asked for.
//
//	stored revisions of a version or a binary  ─▶ the listed ones lose the mark, every other one of the level gets it
//	stored latest of a version or a binary     ─▶ the revision it names loses the mark
//	404 or 410 of latest or revisions          ─▶ every revision of the version or the binary gets it
//	404 or 410 of a revision's files           ─▶ that revision gets it
//
// The version's own mark (version_upstream_gone, VersionLister) says that the upstream lists no revision of it (Q-CONAN-78).

// recordListed records what a stored latest or revisions says of the revisions of its level, in the fill's transaction. A document the
// engine keeps older than the stored one says nothing (R-REPO-026).
func recordListed(ctx context.Context, tx formats.Tx, ev formats.FillEvent, fill *docFill) error {
	if ev.StoredAt.After(ev.FetchedAt) {
		return nil
	}
	whole := fill.d.kind == docRevisions
	if !whole && fill.d.kind != docLatest {
		return nil
	}
	st, err := portOf(ev.Data)
	if err != nil {
		return err
	}
	listed := make([]string, len(fill.a.revisions))
	for i, r := range fill.a.revisions {
		listed[i] = r.Revision
	}
	return st.UpstreamRevisions(ctx, tx, fill.d.l.key(ev.Repo.ID), listed, whole)
}

// revisionsGone is the document whose 404 or 410 takes revisions with it: latest or revisions of a version or a binary, every revision of
// it, and the files of a recipe or a package revision, that one. A binary search says nothing of a revision.
func revisionsGone(p formats.Path) (document, bool) {
	d, ok := documentOf(p)
	return d, ok && (d.kind == docLatest || d.kind == docRevisions || d.kind == docFiles)
}

// DeletesRevisions implements [formats.RevisionDeletion].
func (remoteAdapter) DeletesRevisions(p formats.Path, _ string) bool {
	_, ok := revisionsGone(p)
	return ok
}

// RevisionsDeleted implements [formats.RevisionDeletion]: the revisions the document took with it are marked.
func (remoteAdapter) RevisionsDeleted(ctx context.Context, tx formats.Tx, ev formats.DeletionEvent) error {
	d, ok := revisionsGone(ev.Path)
	if !ok {
		return nil
	}
	st, err := portOf(ev.Data)
	if err != nil {
		return err
	}
	return st.UpstreamRevisions(ctx, tx, d.l.key(ev.Repo.ID), nil, true)
}
