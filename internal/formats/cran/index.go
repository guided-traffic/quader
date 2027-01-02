package cran

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
)

// The answers of the indexes and of Meta/archive.rds (R-CRAN-005, R-CRAN-009): a shared cache may keep for a minute the list every caller
// without a credential gets (cacheControl); every other is revalidated each time, which the ETag makes a 304.
const (
	listPrivate = "no-cache"
	listPublic  = "public, max-age=60"

	mediaPackages = "text/plain; charset=utf-8"
	mediaGzip     = "application/gzip"
	mediaRDS      = "application/octet-stream"
)

// handleIndex is GET and HEAD of a contrib directory's PACKAGES, PACKAGES.gz and PACKAGES.rds of a local repository (R-CRAN-005,
// R-CRAN-008): rendered from the directory's rows at the request, under its revision, for the caller's view and the endpoint's
// (fileView, R-CRAN-026). A directory of the grammar that holds nothing answers the empty index (Q-CRAN-10). A remote's is its
// upstream's (handleRemoteIndex, R-CRAN-016), a virtual's the merge of its members' (handleVirtualList, R-CRAN-020).
func (f *Format) handleIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	loc, ok := parsePath(rq.Path.Path)
	if !ok || loc.kind != kindIndex {
		return notServed(rq.Path.Path)
	}
	media := mediaPackages
	switch loc.file {
	case FilePackagesGz:
		media = mediaGzip
	case FilePackagesRDS:
		media = mediaRDS
	}
	switch rq.RepoRef().Class {
	case formats.Remote:
		return f.handleRemoteIndex(ctx, rq, w, loc, media)
	case formats.Virtual:
		return f.handleVirtualList(ctx, rq, w, loc, media)
	}
	dir, view := loc.dir, filesView(rq)
	return serveList(ctx, rq, w, dir.String(), loc.path(), media, func(ctx context.Context, st Store, filter nameFilter) ([]byte, error) {
		x, _, err := renderIndex(dir, view.directory(func(begin func(rows.Revision) error, file func(*rows.File) error) error {
			return st.Directory(ctx, rq.RepoRef().ID, dir.String(), begin, file)
		}), filter)
		if err != nil {
			return nil, err
		}
		if x.skipped > 0 {
			logOf(ctx, rq).Warn("cran index left out entries whose values would not read back", "dir", dir.String(), "entries", x.skipped)
		}
		return x.form(ctx, loc.file)
	})
}

// serveList answers a list of a contrib directory of a local repository, an index or Meta/archive.rds (R-CRAN-005, R-CRAN-008,
// R-CRAN-009), rendered by render from the directory's rows under its revision (list.serve). The key holds the revision read before the
// rows: a commit that races the render makes the rows newer than the key, never older, and the next request reads the newer revision.
func serveList(ctx context.Context, rq *formats.Request, w http.ResponseWriter, dir, path, media string,
	render func(ctx context.Context, st Store, filter nameFilter) ([]byte, error),
) error {
	view, err := listView(ctx, rq, path)
	if err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	rev, err := st.Revision(ctx, rq.RepoRef().ID, dir)
	if err != nil {
		return err
	}
	return list{
		variant: path, rev: rev.Revision, media: media, changed: rev.ChangedAt,
		render: func(ctx context.Context, filter nameFilter) ([]byte, error) { return render(ctx, st, filter) },
	}.serve(ctx, rq, w, view)
}

// list is a list of a local or a remote repository: what its rendition is named by, beside the repository, its settings and the endpoint
// with its exposure, and how it is rendered.
type list struct {
	variant string
	rev     int64
	media   string
	changed time.Time
	// cut says that the list names what a remote stores alone, since the caller may not fill it (storedOnly).
	cut bool
	// render reads what the repository stores, for the names the filter lets pass (nil: every name). It runs for every caller of the key,
	// so what a request may be refused, a fetch above all, stands before it (Q-CONDA-44240).
	render func(ctx context.Context, filter nameFilter) ([]byte, error)
}

// serve answers a list for the caller of the view:
//
//	reads every name, or has a read set ─▶ key ─▶ If-None-Match? 304 ─▶ the rendition cache, rendered once per key
//	└ else ─▶ rendered at the request, ETag of the bytes, no Last-Modified, kept for no one
//
// The callers who read every name share one rendition, and so do those of one read set (Q-CRAN-21610). Its ETag is a hash of the key, so a
// 304 renders nothing.
func (l list) serve(ctx context.Context, rq *formats.Request, w http.ResponseWriter, view *callerView) error {
	cache := cacheControl(ctx, rq, !l.cut)
	key, kept := view.key(formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: l.variant, Encoding: "identity", Endpoint: rq.Endpoint.Name, Exposure: rq.Endpoint.ExposureFingerprint,
		Settings: strconv.FormatInt(rq.Repo.Serving, 10), RenderVersion: RenderVersion, RevSeq: formats.RevSeq(l.rev),
	})
	if !kept {
		body, err := l.render(ctx, view.names())
		if err != nil {
			return err
		}
		// The time of the directory moves with names this caller is not shown (R-EP-018).
		return answerList(w, rq, l.media, cache, body, contentETag(sha256.Sum256(body)), time.Time{})
	}
	etag := keyETag(key, nil)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return notModified(w, cache, etag, l.changed)
	}
	body, err := rq.Host.Renditions().Load(ctx, key, func(ctx context.Context) ([]byte, error) { return l.render(ctx, view.names()) })
	if err != nil {
		return err
	}
	return writeList(w, rq.Method, l.media, cache, body, etag, l.changed)
}

// cacheControl is the Cache-Control of a list (R-CRAN-008): public for the one every caller without a credential gets of a repository
// readable without one. A list is whole when no member is missing from it and no part of it is cut to what a remote stores.
func cacheControl(ctx context.Context, rq *formats.Request, whole bool) string {
	if whole && rq.Subject.Anonymous && rq.Host.ReadableAnonymously(ctx, rq) {
		return listPublic
	}
	return listPrivate
}

// contentETag is the strong validator of a list made for one request: a hash of its bytes alone.
func contentETag(sum [32]byte) string { return `"` + hex.EncodeToString(sum[:16]) + `"` }

// answerList answers a rendered list, 304 to an If-None-Match that names its ETag.
func answerList(w http.ResponseWriter, rq *formats.Request, media, cache string, body []byte, etag string, changed time.Time) error {
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return notModified(w, cache, etag, changed)
	}
	return writeList(w, rq.Method, media, cache, body, etag, changed)
}

// keyETag is the strong validator of a kept list: a hash of its rendition's key, and of its body where the key does not name all it is made
// from (a virtual repository's merge). The key's read set is made with a key of the installation (Q-ARCH-88660).
func keyETag(k formats.RenditionKey, body []byte) string {
	h := sha256.New()
	for _, s := range []string{
		strconv.FormatInt(k.Repo.ID, 10), strconv.FormatInt(int64(k.RevSeq), 10), k.Variant, k.Encoding, k.BaseURL, k.Endpoint, k.Exposure,
		k.ReadSet, k.Settings, strconv.Itoa(k.RenderVersion),
	} {
		_, _ = io.WriteString(h, s)
		_, _ = h.Write([]byte{0})
	}
	_, _ = h.Write(body)
	return `"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`
}

// ifNoneMatch reports whether an If-None-Match header names etag, by the weak comparison RFC 9110 asks of it.
func ifNoneMatch(header, etag string) bool {
	if header == "" {
		return false
	}
	for _, c := range strings.Split(header, ",") {
		c = strings.TrimSpace(c)
		if c == "*" || strings.TrimPrefix(c, "W/") == etag {
			return true
		}
	}
	return false
}

// listHeaders are the headers of a list's answer, its 304 included.
func listHeaders(w http.ResponseWriter, cache, etag string, changed time.Time) {
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", cache)
	if !changed.IsZero() {
		h.Set("Last-Modified", changed.UTC().Format(http.TimeFormat))
	}
}

func notModified(w http.ResponseWriter, cache, etag string, changed time.Time) error {
	listHeaders(w, cache, etag, changed)
	w.WriteHeader(http.StatusNotModified)
	return nil
}

func writeList(w http.ResponseWriter, method, media, cache string, body []byte, etag string, changed time.Time) error {
	listHeaders(w, cache, etag, changed)
	h := w.Header()
	h.Set("Content-Type", media)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if method == http.MethodHead {
		return nil
	}
	_, err := w.Write(body)
	return err
}
