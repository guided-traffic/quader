package cran

import (
	"bytes"
	"context"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The shadowing check of a remote member (repositories-and-proxy.md R-REPO-048, formats/cran.md R-CRAN-019, Q-CRAN-77): a repository root
// has no document per package, so the check reads the package lists the remote stores and the names it holds files of: the source list,
// and the list of every platform and R version its clients have read, since a name can stand among built packages alone. Only the source
// list is fetched for the check: a remote that stores none yet, and no list with the name, is unknown, the fill of its index is queued
// (the job cran-remote-index), and the engine asks again until the fill has stored it, at most 10 s. An offline remote fetches nothing
// and serves only what it stores, so without a stored list of the name it does not serve it (R-REPO-048 step 3, Q-CRAN-77). A remote
// online whose upstream fails stays unknown: the upstream may list the name (H-4591).
//
//	ServesName ─▶ a live file of the name the remote holds ─▶ served
//	           ─▶ each stored list, a directory's PACKAGES.gz, else its PACKAGES, parsed once per content ─▶ one lists the name: served
//	           ─▶ no list has the name, one could not be read ─▶ that error: the check stays undetermined
//	           ─▶ no list has the name, the source list stored or the remote offline ─▶ not served
//	           ─▶ no list has the name, no source list, online ─▶ QueueIndexFill ─▶ job cran-remote-index ─▶ FillIndex ─▶ unknown until then

var _ formats.NameServer = remoteAdapter{}

// ServesName implements [formats.NameServer]. A name is compared as written (R-CRAN-003). The virtual repository's settings name no
// scope: R reads the source index of every repository it names.
func (a remoteAdapter) ServesName(ctx context.Context, h formats.Host, q formats.NameQuery) (served, known bool, err error) {
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return false, false, err
	}
	held, err := st.StoredVersions(ctx, q.Remote.ID, q.Name, 1)
	if err != nil || len(held) > 0 {
		return len(held) > 0, err == nil, err
	}
	lists, err := st.RemoteIndexes(ctx, q.Remote.ID)
	if err != nil {
		return false, false, err
	}
	served, err = anyLists(ctx, h.Readings(), st, lists, q.Name)
	switch {
	case served:
		return true, true, nil
	case err != nil:
		return false, false, err
	case hasSourceIndex(lists) || q.Offline:
		return false, true, nil
	}
	return false, false, st.QueueIndexFill(ctx, q.Remote.ID)
}

// anyLists reports whether one of the stored lists names the package. A list that cannot be read hides no other: they are read on, and
// its error is the answer only when none of them has the name.
func anyLists(ctx context.Context, c formats.ReadingCache, st Store, lists []rows.StoredDocument, name string) (bool, error) {
	var unread error
	for _, d := range lists {
		x, err := remoteIndex(ctx, c, st, d)
		switch {
		case err == nil && x.lists(name):
			return true, nil
		case err != nil && ctx.Err() != nil:
			return false, err
		case err != nil && unread == nil:
			unread = err
		}
	}
	return false, unread
}

// hasSourceIndex reports that the source list is among a remote's stored lists, where it is the first (RemoteIndexes).
func hasSourceIndex(lists []rows.StoredDocument) bool { return len(lists) > 0 && lists[0].Source() }

// remoteIndex is a package list a remote stores, parsed once per content and kept with the lists the remote's routes parsed.
func remoteIndex(ctx context.Context, c formats.ReadingCache, st Store, d rows.StoredDocument) (*upstreamIndex, error) {
	l, ok := parsePath(d.Path)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "cran: a stored package list lies outside the directories R reads: "+d.Path)
	}
	return loadIndex(ctx, c, l.dir, l.file, d.SHA256, func(ctx context.Context) (*upstreamIndex, error) {
		return openIndex(ctx, st, d, l.dir)
	})
}

// openIndex reads a stored package list whole, charged beside what readUpstreamIndex makes of it.
func openIndex(ctx context.Context, st Store, d rows.StoredDocument, dir contribDir) (*upstreamIndex, error) {
	release, err := workmem.Charge(ctx, d.Size)
	if err != nil {
		return nil, err
	}
	defer release()
	rc, err := st.OpenDocument(ctx, d)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(untrusted.WithContext(ctx, untrusted.Limit(rc, MaxDocumentBytes)))
	if err != nil {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "A package list the remote stores could not be read.", errs.WithCause(err))
	}
	return readUpstreamIndex(ctx, bytes.NewReader(b), strings.HasSuffix(d.Path, ".gz"), dir)
}

// FillIndex is the work of the job cran-remote-index (R-CRAN-019): the source index through the remote's background upstream, fetched or
// revalidated when stale, PACKAGES where PACKAGES.gz is missing, so that the shadowing check finds it stored.
func FillIndex(ctx context.Context, up discover.Upstream) error {
	for _, file := range []string{FilePackagesGz, FilePackages} {
		if _, found, err := up.Document(ctx, dirSources+"/"+file, ""); err != nil || found {
			return err
		}
	}
	return nil
}
