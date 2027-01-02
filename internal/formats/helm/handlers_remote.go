package helm

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
)

// handleRemoteIndex is GET and HEAD of `index.yaml` of a remote repository (R-HELM-013): the upstream's index is brought up to date
// through the engine (fresh 600 s, revalidated by its ETag, its fill writing the rows of the entries that changed), and Quader's index is
// rendered from the rows as a local one is (R-HELM-006): relative URLs, a rendition per revision of the rows, without `serverInfo`. It
// lists the versions the upstream lists and those the remote stored that it no longer lists (R-REPO-029), less the versions the
// repository's delivery rules hold back (R-CUR-003) and the archives the caller may not read. An upstream without an index is 404, and an
// index the object store never took is its refusal (neverListed). The
// cache view (`<key>~cache`, R-REPO-032) lists the versions the remote stored and no other. A caller whose read depends on the chart
// brings the upstream's index up to date when it may fill the remote anywhere (formats.Request.WithRepositoryFill, Q-HELM-43): its grants
// name charts and no index.
//
//	read scope ─▶ Metadata(index.yaml) ─▶ revision ─▶ key (rules, endpoint) ─▶ If-None-Match? 304 ─▶ rendition? ─▶ else render: PathsDecision ─▶ rows ─▶ rules ─▶ decided by the batch
func (f *Format) handleRemoteIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	scope, all, err := indexReader(ctx, rq)
	if err != nil {
		return err
	}
	if !all {
		rq = rq.WithRepositoryFill()
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, remoteIndexPath(), "")
	if err != nil {
		return err
	}
	if doc.Status.Negative {
		return errs.NotFoundBecause("the upstream has no index.yaml", errs.WithHeader("Cache-Status", doc.Status.Header))
	}
	if err := neverListed(ctx, st, rq.RepoRef().ID, doc); err != nil {
		return err
	}
	if doc.Status.Header != "" {
		w.Header().Set("Cache-Status", doc.Status.Header)
	}
	links := rq.Host.Links(rq)
	key := formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: fileIndex + "@remote", Encoding: "identity", BaseURL: links.Base(), Endpoint: rq.Endpoint.Name,
		Exposure: formats.DocumentFingerprint(rq), Settings: strconv.FormatInt(rq.Repo.Serving, 10), RenderVersion: RenderVersion,
	}
	set := formats.Delivery(rq)
	read := st.RemoteIndexRows
	if rq.CacheView {
		// The cache view lists what the remote holds, the archives it stored, and nothing it would fetch (R-REPO-032).
		key.Variant, read = fileIndex+"@remote~cache", st.IndexRows
	}
	source := func(begin func(rows.Revision) error, row func(*rows.IndexRow) error) error {
		var rev rows.Revision
		return read(ctx, rq.RepoRef().ID, func(r rows.Revision) error {
			rev = r
			return begin(r)
		}, func(r *rows.IndexRow) error {
			if set != nil && !set.Decide(r.Name, canonical(r.Display)).Delivered {
				return nil
			}
			if r.UploadedAt.IsZero() {
				r.UploadedAt = rev.ChangedAt // an entry without `created`: the time of the fill that read it
			}
			return row(r)
		})
	}
	return serveIndex(ctx, rq, w, st, key, source, "", scope, all)
}

// errListed ends a read of the index's rows at the first one.
var errListed = errors.New("helm: the index has a row")

// neverListed is the refusal of an index the object store did not take (formats.RemoteDocument.RowsMissing) while no row of an earlier one
// says what the upstream lists: an index rendered then would be empty. nil where a row exists, and for every index that is stored.
func neverListed(ctx context.Context, st Store, repoID int64, doc *formats.RemoteDocument) error {
	refusal := doc.RowsMissing()
	if refusal == nil {
		return nil
	}
	err := st.RemoteIndexRows(ctx, repoID, func(rows.Revision) error { return nil }, func(*rows.IndexRow) error { return errListed })
	switch {
	case errors.Is(err, errListed):
		return nil
	case err != nil:
		return err
	}
	return refusal
}

// handleRemoteFile answers GET and HEAD of a remote's chart archive or provenance file (R-HELM-013), whose read the caller passed: the
// stored item, or one fetch from the address the index names, an archive checked against its entry's digest (BeforeArtifact). A HEAD of
// an archive names its version without fetching more of it: a probe (R-REPO-065, Q-HELM-18), the version's archive alone, as
// VersionProbe names it.
func handleRemoteFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, a archive, path string) error {
	if err := rq.Host.Remote().Artifact(ctx, rq, formats.Path{Path: path}, formats.Digests{}, immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead && rq.Route.Name == routeChartGet {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: a.name, Version: canonical(a.version), Files: []formats.Path{{Path: path}}})
	}
	return nil
}
