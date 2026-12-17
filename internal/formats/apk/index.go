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
// R-APK-015), and as both indexes of a remote and a virtual repository until their packages (APK-4, APK-5). The read check runs first,
// with the not found of a hidden item, so a caller learns nothing of a repository it may not read.
func (f *Format) handleIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	ap, ok := parsePath(rq.Path.Path)
	if !ok || rq.Repo.Class != formats.Local || ap.file != IndexV2 && ap.file != IndexV3 {
		return errs.NotFoundBecause("the directory has no index " + rq.Path.Path)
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
