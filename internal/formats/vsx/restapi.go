package vsx

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// Open VSX's read API below the repository (R-VSX-010): the extension's documents, its files, the search and the queries, a key, the
// registry's version. A remote answers here the .vsix of a version (R-VSX-012, R-VSX-014), which ovsx and Theia download, and the .sha256,
// the .sigzip and the key beside it as the upstream wrote them (R-VSX-015), which ovsx verify reads; the documents rendered from the rows,
// the files read from a .vsix, the search, the queries and the version are VSX-5's and answer 404 until then.

// fileCacheControl is the Cache-Control of a version's file: Open VSX takes a version once, so its files never change. Private: whether
// the anonymous principal may read a file is a decision of the repository's policies, which a shared cache cannot follow.
const fileCacheControl = "private, max-age=31536000, immutable"

// mediaText is the type of a .sha256.
const mediaText = "text/plain; charset=utf-8"

// handleFile is GET and HEAD of api/<ns>/<ext>[/<tp>]/<v>/file/<name>.vsix: the .vsix of the version and platform, fetched and checked
// once by a remote; a version the delivery rules hold back is refused before anything is asked of the upstream. A .vsix not yet stored
// is prepared here (prepareVSIX): its listing, its .sha256 and its signature's files, so the engine holds the bytes to the digest. A HEAD
// names its version without fetching more of it: a probe (R-REPO-065), whose download the host decides.
func (f *Format) handleFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	l, ok := vsixOf(rq.Params)
	if !ok {
		return notFound("file " + short(rq.Params.Get(paramName)))
	}
	p := formats.Path{Path: l.stored()}
	if err := readable(ctx, rq, l, rules.KindArtifact); err != nil {
		return err
	}
	var d formats.Digests
	if _, cached, err := rq.Host.Remote().Cached(ctx, rq, p); err != nil {
		return err
	} else if !cached && !rq.CacheView {
		if d, err = prepareVSIX(ctx, rq.Host, rq, l); err != nil {
			return err
		}
	}
	if err := rq.Host.Remote().Artifact(ctx, rq, p, d, immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: l.ext.id(), Version: l.version, Files: []formats.Path{p}})
	}
	return nil
}

// handleFileDocument is GET and HEAD of another file of a version: a remote answers the .sha256 and the .sigzip as the upstream wrote
// them; a file read from the .vsix (package.json, the README, the icon) is VSX-5's.
func (f *Format) handleFileDocument(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	l, ok := fileOf(rq.Params)
	if !ok {
		return notServedYet()
	}
	if err := readable(ctx, rq, l, rules.KindDocument); err != nil {
		return err
	}
	media := mediaText
	if l.kind == fileSigzip {
		media = mediaZip
	}
	return serveDocument(ctx, rq, w, l.stored(), media, l.fileName())
}

// readable is what every file of a version asks before the remote is read: that the caller may read it, that the repository is a remote,
// that the delivery rules and the endpoint's view deliver the version.
func readable(ctx context.Context, rq *formats.Request, l location, kind rules.RefusalKind) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{
		Package: l.ext.id(), Version: l.version, Path: l.stored(), Actions: []formats.Action{formats.ActionRead},
	}); err != nil {
		return err
	}
	if rq.RepoRef().Class != formats.Remote {
		return notFound("file " + l.fileName())
	}
	if err := formats.Undelivered(rq, l.ext.id(), l.version, kind); err != nil {
		return err
	}
	if view := formats.DocumentView(rq); view != nil && (!view.Package(l.ext.id()) || !view.Version(l.ext.id(), l.version)) {
		return notFound("file " + l.fileName())
	}
	return nil
}

// serveDocument answers a document of the upstream as it is stored, read through the remote's engine (fetched once, kept for the
// metadata period), with its digest as the ETag and the answers of If-None-Match.
func serveDocument(ctx context.Context, rq *formats.Request, w http.ResponseWriter, path, media, what string) error {
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: path}, "")
	if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
		return notFound(what)
	}
	if err != nil {
		return err
	}
	if doc.Status.Header != "" {
		w.Header().Set("Cache-Status", doc.Status.Header)
	}
	if doc.Status.Negative {
		return notFound(what)
	}
	body, err := doc.Bytes(ctx)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", fileCacheControl)
	h.Set("X-Content-Type-Options", "nosniff")
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", media)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err = w.Write(body)
	return err
}

// ifNoneMatch reports whether an If-None-Match names the ETag, weakly compared (RFC 9110 section 13.1.2), or is "*".
func ifNoneMatch(header, etag string) bool {
	for _, c := range strings.Split(header, ",") {
		if c = strings.TrimSpace(c); c == "*" || strings.TrimPrefix(c, "W/") == etag {
			return true
		}
	}
	return false
}

// immutableWriter sets fileCacheControl on the status line of an answer that carries or validates a .vsix: the core's serving sets the
// revalidation header of a stored file, which a version taken once outgrows.
type immutableWriter struct{ http.ResponseWriter }

func (w immutableWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		w.Header().Set("Cache-Control", fileCacheControl)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w immutableWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// handleExtension is GET api/<ns>/<ext>[/<tp>][/<v>]: the extension's document (VSX-5).
func (f *Format) handleExtension(context.Context, *formats.Request, http.ResponseWriter) error {
	return notServedYet()
}

// handleSearch is GET api/-/search: Open VSX's search (VSX-5).
func (f *Format) handleSearch(context.Context, *formats.Request, http.ResponseWriter) error {
	return notServedYet()
}

// handleRESTQuery is GET api/-/query and api/v2/-/query: Open VSX's queries (VSX-5).
func (f *Format) handleRESTQuery(context.Context, *formats.Request, http.ResponseWriter) error {
	return notServedYet()
}

// handlePublicKey is GET and HEAD of api/-/public-key/<id>: on a remote the upstream's key as stored, which ovsx verify reads beside a
// .sigzip (R-VSX-015). A key belongs to no extension.
func (f *Format) handlePublicKey(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	id := rq.Params.Get(paramKey)
	p := keyPath(id)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: p, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	if rq.RepoRef().Class != formats.Remote {
		return notFound("key " + id)
	}
	return serveDocument(ctx, rq, w, p, mediaPEM, "key "+id)
}

// handleVersion is GET api/version: the registry's version (VSX-5).
func (f *Format) handleVersion(context.Context, *formats.Request, http.ResponseWriter) error {
	return notServedYet()
}
