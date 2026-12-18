package apk

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// handleIndex is GET and HEAD of an index of an architecture directory (R-APK-006): APKINDEX.tar.gz and Packages.adb of a local
// repository are the generated items the job apk-index publishes (internal/formatdata/apk), served with the ETag, Last-Modified and the
// conditional answers of every stored item, so apk's If-Modified-Since and a proxy's revalidation answer 304 while the pair is unchanged.
// A directory without packages has none: 404, as every other index name of the layout (an OpenWrt feed's packages.adb is a remote's,
// R-APK-015). A remote serves its upstream's indexes (serveRemoteIndex), a virtual repository the merge of its members' (R-APK-018,
// handleVirtualIndex). On an endpoint with exposure rules a local repository's pair is cut to what the endpoint exposes
// (serveExposedIndex, Q-APK-74). The read check runs first, with the not found of a hidden item, so a caller learns nothing of a
// repository it may not read.
func (f *Format) handleIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	ap, ok := parsePath(rq.Path.Path)
	switch {
	case ok && rq.Repo.Class == formats.Remote:
		return f.serveRemoteIndex(ctx, rq, w, ap)
	case ok && rq.Repo.Class == formats.Virtual:
		return f.handleVirtualIndex(ctx, rq, w, ap)
	}
	if !ok || rq.Repo.Class != formats.Local || ap.file != IndexV2 && ap.file != IndexV3 {
		return errs.NotFoundBecause("the directory has no index " + rq.Path.Path)
	}
	if rq.Endpoint.Rules {
		return f.serveExposedIndex(ctx, rq, w, ap)
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), rq.Path)
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return errs.NotFoundBecause("the directory has no index " + rq.Path.Path)
	}
	return rq.Host.Items().Serve(ctx, rq, w, it, formats.ServeMayRevalidate)
}
