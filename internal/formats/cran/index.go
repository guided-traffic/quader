package cran

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
)

// The answers of the indexes and of Meta/archive.rds (R-CRAN-005, R-CRAN-009): a repository that needs a credential revalidates every
// time, which the ETag makes a 304; a public one may be kept for a minute.
const (
	listPrivate = "no-cache"
	listPublic  = "public, max-age=60"

	mediaPackages = "text/plain; charset=utf-8"
	mediaGzip     = "application/gzip"
	mediaRDS      = "application/octet-stream"
)

// rendering is a list rendered for one caller: its bytes and the revision of the rows it was read from.
type rendering struct {
	body []byte
	rev  rows.Revision
}

// renderer renders a list of the rows the caller's filter lets pass; a nil filter lets every name pass.
type renderer func(ctx context.Context, st Store, filter nameFilter) (rendering, error)

// handleIndex is GET and HEAD of a contrib directory's PACKAGES, PACKAGES.gz and PACKAGES.rds of a local repository (R-CRAN-005,
// R-CRAN-008): rendered from the directory's rows at the request, under its revision, for the caller's view. A directory of the grammar
// that holds nothing answers the empty index (Q-CRAN-10).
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
	dir := loc.dir
	return serveList(ctx, rq, w, dir.String(), loc.path(), media, func(ctx context.Context, st Store, filter nameFilter) (rendering, error) {
		x, rev, err := renderIndex(dir, func(begin func(rows.Revision) error, file func(*rows.File) error) error {
			return st.Directory(ctx, rq.RepoRef().ID, dir.String(), begin, file)
		}, filter)
		if err != nil {
			return rendering{}, err
		}
		if x.skipped > 0 {
			logOf(ctx, rq).Warn("cran index left out entries whose values would not read back", "dir", dir.String(), "entries", x.skipped)
		}
		body, err := x.form(loc.file)
		return rendering{body: body, rev: rev}, err
	})
}

// serveList answers a list of a contrib directory, an index or Meta/archive.rds (R-CRAN-005, R-CRAN-008, R-CRAN-009):
//
//	reads all? ─▶ the directory's revision (one indexed query) ─▶ key ─▶ If-None-Match? 304 ─▶ the rendition cache, rendered once per key
//	└ reads by name ─▶ the caller's filter ─▶ rendered at the request, ETag of the key and the body
//
// A caller who reads the whole repository gets the rendition every such caller gets: its ETag is a hash of the key, so a 304 costs the
// revision's query alone. A caller whose read depends on the name renders on every request (Q-CRAN-56), and its ETag is the key's with the
// body's digest, so that it moves with what that caller sees. The key holds the revision read before the rows: a commit that races the
// render makes the rows newer than the key, never older, and the next request reads the newer revision.
func serveList(ctx context.Context, rq *formats.Request, w http.ResponseWriter, dir, path, media string, render renderer) error {
	filter, err := listView(ctx, rq, path)
	if err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	key := formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: path, Encoding: "identity", Endpoint: rq.Endpoint.Name, Exposure: rq.Endpoint.ExposureFingerprint,
		Settings: strconv.FormatInt(rq.Repo.Version, 10), RenderVersion: RenderVersion,
	}
	cache := listPrivate
	if rq.Host.ReadableAnonymously(ctx, rq) {
		cache = listPublic
	}
	if filter == nil {
		rev, err := st.Revision(ctx, key.Repo.ID, dir)
		if err != nil {
			return err
		}
		key.RevSeq = formats.RevSeq(rev.Revision)
		etag := keyETag(key, nil)
		if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
			return notModified(w, cache, etag, rev.ChangedAt)
		}
		body, err := rq.Host.Renditions().Load(ctx, key, func(ctx context.Context) ([]byte, error) {
			r, err := render(ctx, st, nil)
			return r.body, err
		})
		if err != nil {
			return err
		}
		return writeList(w, rq.Method, media, cache, body, etag, rev.ChangedAt)
	}
	r, err := render(ctx, st, filter)
	if err != nil {
		return err
	}
	key.RevSeq = formats.RevSeq(r.rev.Revision)
	sum := sha256.Sum256(r.body)
	etag := keyETag(key, sum[:])
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return notModified(w, cache, etag, r.rev.ChangedAt)
	}
	return writeList(w, rq.Method, media, cache, r.body, etag, r.rev.ChangedAt)
}

// keyETag is the strong validator of a list: a hash of its rendition's key, and of its body when the caller's read decided its rows.
func keyETag(k formats.RenditionKey, body []byte) string {
	h := sha256.New()
	for _, s := range []string{
		strconv.FormatInt(k.Repo.ID, 10), strconv.FormatInt(int64(k.RevSeq), 10), k.Variant, k.Encoding, k.BaseURL, k.Endpoint, k.Exposure,
		k.Settings, strconv.Itoa(k.RenderVersion),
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

// OnItemsRemoved runs in the transaction that removed package files of a local repository: the delete of a file through the items API or
// /files/, a cleanup rule, the purge of the trash. It raises the revision of each contrib directory a removed file was in (R-CRAN-008), so
// that no replica serves an index or an archive.rds rendered before the removal; the lists read only files whose items are live, so a
// file in the trash or removed for good is in none of them. The rows of the removed files and their versions are R-CRAN-014's
// (package CRAN-6).
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	return raiseDirectories(ctx, tx, e)
}

var _ formats.ItemsRestorer = (*Format)(nil)

// OnItemsRestored runs in the transaction that restored package files from the trash: it raises the revision of each contrib directory a
// restored file is in (R-CRAN-008), so that the next index lists it again.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	return raiseDirectories(ctx, tx, e)
}

// raiseDirectories raises the revision of each contrib directory of the event's package files of a local repository, in the order of the
// directories' paths, as every commit takes their rows.
func raiseDirectories(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local {
		return nil
	}
	var dirs []string
	for _, it := range e.Items {
		if l, ok := parsePath(it.Item.Path); ok && l.kind == kindFile {
			dirs = append(dirs, l.dir.String())
		}
	}
	if len(dirs) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	slices.Sort(dirs)
	for _, d := range slices.Compact(dirs) {
		if _, err := st.RaiseRevision(ctx, tx, e.Repo.ID, d); err != nil {
			return err
		}
	}
	return nil
}
