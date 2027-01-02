package hex

import (
	"context"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The answers of a remote (R-HEX-016, R-HEX-017): packages/<name> rendered from the rows its upstream's verified Package wrote and signed
// with the remote's own key, and a release's tarball and documentation fetched once. names and versions list what the remote holds
// (Q-HEX-24) through the handlers of render.go.

// byClass answers a route with the handler of the repository's class.
func byClass(local, remote, virtual formats.HandlerFunc) formats.HandlerFunc {
	return func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
		switch rq.RepoRef().Class {
		case formats.Remote:
			return remote(ctx, rq, w)
		case formats.Virtual:
			return virtual(ctx, rq, w)
		}
		return local(ctx, rq, w)
	}
}

// upstreamListing are the releases a remote lists of a package, and the fields of its Package Quader does not know.
type upstreamListing struct {
	releases []rows.Served
	unknown  []byte
}

// remoteListing reads the upstream's Package of a name under its period and returns what the remote lists of it: the upstream's releases
// and those the remote holds that the upstream no longer lists (Q-REPO-494); all of them still where the upstream deleted the package since,
// and those the remote holds alone where it stored no Package of it. A Package the object store did not take, and of which there is no
// earlier one, is its refusal.
// It decides nothing about the caller. w takes the Cache-Status of the answer; nil takes none.
func remoteListing(ctx context.Context, rq *formats.Request, w http.ResponseWriter, name string) (upstreamListing, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return upstreamListing{}, err
	}
	doc, err := readPackage(ctx, rq.Host, rq, name)
	if err != nil {
		return upstreamListing{}, err
	}
	if w != nil && doc.Status.Header != "" {
		w.Header().Set("Cache-Status", doc.Status.Header)
	}
	repo := rq.RepoRef().ID
	if doc.Status.Negative {
		held, err := st.PackageReleases(ctx, repo, name)
		return upstreamListing{releases: held}, err
	}
	pkg, found, err := st.UpstreamPackage(ctx, repo, name)
	if err != nil {
		return upstreamListing{}, err
	}
	if !found {
		if err := doc.RowsMissing(); err != nil {
			return upstreamListing{}, err
		}
		// The cleanup took the package between the two reads.
		return upstreamListing{}, errs.E(errs.Unavailable, errs.CodeUnavailable, "What the remote stored of "+short(name)+" is read again; try "+
			"again.", errs.WithRetryAfter(time.Second))
	}
	rs, err := st.UpstreamReleases(ctx, repo, name)
	return upstreamListing{releases: rs, unknown: pkg.Unknown}, err
}

// handleRemotePackage is GET and HEAD of packages/<name> on a remote (R-HEX-016): the releases the caller may read, oldest first, under the
// remote's own signature and with its own name of the repository.
func (f *Format) handleRemotePackage(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := parsePath(rq.Path.Path).name
	target := formats.Target{Package: name, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if err := formats.Undelivered(rq, name, "", rules.KindDocument); err != nil {
		return err
	}
	if view := formats.DocumentView(rq); view != nil && !view.Package(name) {
		return notServed("package " + short(name))
	}
	l, err := remoteListing(ctx, rq, w, name)
	if err != nil {
		return err
	}
	msg, err := f.visiblePackage(ctx, rq, name, l.releases)
	if err != nil {
		return err
	}
	msg.Unknown = l.unknown
	return f.writeSigned(ctx, rq, w, PackagePath(name), msg.Marshal())
}

// handleRemoteFile is GET and HEAD of a tarball and of a documentation on a remote (R-HEX-017): the stored item, or one fetch from the
// upstream behind BeforeArtifact. A release the delivery rules hold back is refused before anything is asked of the upstream. A HEAD of a
// tarball names its release without fetching more of it: a probe (R-REPO-065), whose download the host decides.
func (f *Format) handleRemoteFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	l := parsePath(rq.Path.Path)
	p := formats.Path{Path: rq.Path.Path}
	target := formats.Target{Package: l.name, Version: l.version, Path: p.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if err := formats.Undelivered(rq, l.name, l.version, rules.KindArtifact); err != nil {
		return err
	}
	if view := formats.DocumentView(rq); view != nil && (!view.Package(l.name) || !view.Version(l.name, l.version)) {
		return notServed("release " + short(l.version) + " of " + short(l.name))
	}
	file := fileWriter{ResponseWriter: w, media: MediaTarball, cache: immutableCacheControl}
	if l.kind == kindDocs {
		file.media, file.cache = MediaDocs, docCacheControl
	}
	if err := rq.Host.Remote().Artifact(ctx, rq, p, formats.Digests{}, file); err != nil {
		return err
	}
	if rq.Method == http.MethodHead && l.kind == kindTarball {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: l.name, Version: l.version, Files: []formats.Path{p}})
	}
	return nil
}
