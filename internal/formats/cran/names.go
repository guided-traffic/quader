package cran

import (
	"bytes"
	"context"
	"io"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The shadowing check of a remote member (repositories-and-proxy.md R-REPO-048, formats/cran.md R-CRAN-019, Q-CRAN-77): a repository root
// has no document per package, so the check reads the source index the remote stores and the names it holds files of. A remote that
// stores no source index yet is unknown: the fill of its index is queued (the job cran-remote-index), and the engine asks again until the
// fill has stored it, at most 10 s. An offline remote fetches nothing and serves only what it stores, so without a stored index it does
// not serve the name (R-REPO-048 step 3, Q-CRAN-77). A remote online whose upstream fails stays unknown: the upstream may list the name (H-4591).
//
//	ServesName ─▶ a live file of the name the remote holds ─▶ served
//	           ─▶ the stored PACKAGES.gz, else PACKAGES, parsed once per content ─▶ lists the name: served; else not served
//	           ─▶ neither stored, offline ─▶ not served
//	           ─▶ neither stored, online ─▶ QueueIndexFill ─▶ job cran-remote-index ─▶ FillIndex ─▶ unknown until it is stored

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
	d, found, err := st.RemoteSourceIndex(ctx, q.Remote.ID)
	if err != nil {
		return false, false, err
	}
	switch {
	case !found && q.Offline:
		return false, true, nil
	case !found:
		return false, false, st.QueueIndexFill(ctx, q.Remote.ID)
	}
	x, err := storedSourceIndex(ctx, h.Readings(), st, d)
	if err != nil {
		return false, false, err
	}
	return x.lists(q.Name), true, nil
}

// storedSourceIndex is a remote's stored source index, parsed once per content and kept with the indexes the remote's routes parsed.
func storedSourceIndex(ctx context.Context, c formats.ReadingCache, st Store, d rows.StoredDocument) (*upstreamIndex, error) {
	return loadIndex(ctx, c, contribDir{kind: dirSource}, path.Base(d.Path), d.SHA256, func(ctx context.Context) (*upstreamIndex, error) {
		return openSourceIndex(ctx, st, d)
	})
}

// openSourceIndex reads a stored source index whole, charged beside what readUpstreamIndex makes of it.
func openSourceIndex(ctx context.Context, st Store, d rows.StoredDocument) (*upstreamIndex, error) {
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
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The source index the remote stores could not be read.", errs.WithCause(err))
	}
	return readUpstreamIndex(ctx, bytes.NewReader(b), strings.HasSuffix(d.Path, ".gz"), contribDir{kind: dirSource})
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
