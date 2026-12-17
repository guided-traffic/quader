package conda

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
)

// RenderVersion is the version of the indexes' rendering: it is part of a rendition's key and its ETag, and rises when the bytes of an
// index from the same rows change.
const RenderVersion = 1

// The answers of the indexes (R-CONDA-006, R-CONDA-007): revalidated on every use, since they change with every commit.
const (
	indexCacheControl = "private, max-age=0, must-revalidate"
	mediaShardIndex   = "application/octet-stream"
	mediaRepodata     = "application/json"
	mediaRepodataZst  = "application/zstd"
)

// rendering is an index rendered for one caller: its bytes and the revision of the rows it was read from. found is false for a subdir
// that lists nothing other than noarch, whose index is 404 (R-CONDA-006, R-CONDA-007).
type rendering struct {
	body  []byte
	rev   rows.Revision
	found bool
}

// renderer renders an index of the rows the caller's filter lets pass; a nil filter lets every name pass.
type renderer func(ctx context.Context, filter nameFilter) (rendering, error)

// handleShardIndex is GET and HEAD of `<subdir>/repodata_shards.msgpack.zst` of a local repository (R-CONDA-006, R-CONDA-010): the
// current shards' names and hashes, rendered at the request, keyed by the repository's revision and filtered by what the caller reads.
func (f *Format) handleShardIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.RepoRef().Class {
	case formats.Remote:
		return f.handleRemoteShardIndex(ctx, rq, w)
	case formats.Virtual:
		return f.handleVirtualShardIndex(ctx, rq, w)
	}
	return f.serveIndex(ctx, rq, w, mediaShardIndex, func(st Store, cp condaPath) renderer {
		return func(ctx context.Context, filter nameFilter) (rendering, error) {
			return renderShardIndex(ctx, st, rq.RepoRef().ID, cp.subdir, filter)
		}
	})
}

// handleRepodata is GET and HEAD of `<subdir>/repodata.json` and `<subdir>/repodata.json.zst` of a local repository (R-CONDA-007,
// R-CONDA-010): the live records written by the streaming writer, the `.zst` the same bytes compressed.
func (f *Format) handleRepodata(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.RepoRef().Class {
	case formats.Remote:
		return f.handleRemoteRepodata(ctx, rq, w)
	case formats.Virtual:
		return f.handleVirtualRepodata(ctx, rq, w)
	}
	media := mediaRepodata
	if strings.HasSuffix(rq.Path.Path, ".zst") {
		media = mediaRepodataZst
	}
	return f.serveIndex(ctx, rq, w, media, func(st Store, cp condaPath) renderer {
		return func(ctx context.Context, filter nameFilter) (rendering, error) {
			r, err := renderRepodata(ctx, st, rq.RepoRef().ID, cp.subdir, filter)
			if err != nil || !r.found || cp.kind != kindRepodataZst {
				return r, err
			}
			r.body, err = repodata.Compress(r.body)
			return r, err
		}
	})
}

// serveIndex answers an index from its rendition, or renders it (R-CONDA-010):
//
//	reads all? ─▶ revision (one indexed query) ─▶ key ─▶ If-None-Match? 304 ─▶ rendition cache? ─▶ else render
//	└ reads by package ─▶ the caller's filter (the subdir's live files, PathsAllowed) ─▶ render, ETag of key and body
//
// A caller who reads the whole repository gets the rendition every such caller gets: its ETag is a hash of the key, so a 304 costs the
// revision's query alone. A caller whose read depends on the package renders on every request (Q-CONDA-37), and its ETag is the key's with
// the body's digest, so that it moves with what that caller sees.
func (f *Format) serveIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter, media string, make func(Store, condaPath) renderer) error {
	cp, ok := parsePath(rq.Path.Path)
	if !ok {
		return notFound(rq.Path.Path)
	}
	all, _, err := readAccess(ctx, rq, cp.path())
	if err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	render := make(st, cp)
	key := formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: cp.path(), Encoding: "identity", Endpoint: rq.Endpoint.Name, Exposure: rq.Endpoint.ExposureFingerprint,
		Settings: strconv.FormatInt(rq.Repo.Version, 10), RenderVersion: RenderVersion,
	}
	var filter nameFilter
	if all {
		rev, err := st.Revision(ctx, key.Repo.ID)
		if err != nil {
			return err
		}
		key.RevSeq = formats.RevSeq(rev.Revision)
		etag := keyETag(key, nil)
		if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
			return notModified(w, etag, rev.ChangedAt)
		}
		if body, ok := rq.Host.Renditions().Get(key); ok {
			return writeIndex(w, rq.Method, media, body, etag, rev.ChangedAt)
		}
	} else if filter, err = callerFilter(ctx, rq, st, cp.subdir); err != nil {
		return err
	}
	r, err := render(ctx, filter)
	if err != nil {
		return err
	}
	if !r.found {
		return notFound(cp.path())
	}
	// The rows carry the revision they were read at, which may be newer than the query above when a commit raced it: the rendering is
	// keyed and validated by its own.
	key.RevSeq = formats.RevSeq(r.rev.Revision)
	var etag string
	if all {
		rq.Host.Renditions().Put(key, r.body)
		etag = keyETag(key, nil)
	} else {
		sum := sha256.Sum256(r.body)
		etag = keyETag(key, sum[:])
	}
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return notModified(w, etag, r.rev.ChangedAt)
	}
	return writeIndex(w, rq.Method, media, r.body, etag, r.rev.ChangedAt)
}

// renderShardIndex writes the shard index of a subdir (R-CONDA-006): the names the filter lets pass with their current shards' hashes,
// created_at the revision's time. A subdir other than noarch without a name is not found.
func renderShardIndex(ctx context.Context, st Store, repoID int64, subdir string, filter nameFilter) (rendering, error) {
	var r rendering
	shards := map[string][32]byte{}
	begin := func(rev rows.Revision) error {
		r.rev = rev
		clear(shards)
		return nil
	}
	entry := func(e rows.ShardEntry) error {
		if filter == nil || filter(e.Name) {
			shards[e.Name] = e.SHA256
		}
		return nil
	}
	if err := st.ShardIndex(ctx, repoID, subdir, begin, entry); err != nil {
		return rendering{}, err
	}
	if len(shards) == 0 && subdir != noarch {
		return rendering{rev: r.rev}, nil
	}
	body, err := repodata.WriteShardIndex(repodata.ShardIndex{
		Info: repodata.IndexInfo{Subdir: subdir, CreatedAt: r.rev.ChangedAt}, Shards: shards,
	})
	if err != nil {
		return rendering{}, err
	}
	r.body, r.found = body, true
	return r, nil
}

// noarch is the subdir every channel has, empty or not (R-CONDA-006, R-CONDA-007).
const noarch = "noarch"

// renderRepodata writes the classic index of a subdir (R-CONDA-007) with the streaming writer: the live records the filter lets pass,
// in the form Classic, every .tar.bz2 file before the first .conda one, each group by file name. A subdir other than noarch without a
// record is not found.
func renderRepodata(ctx context.Context, st Store, repoID int64, subdir string, filter nameFilter) (rendering, error) {
	var (
		r   rendering
		buf bytes.Buffer
		cw  *repodata.Writer
		n   int
	)
	begin := func(rev rows.Revision) error {
		buf.Reset()
		r.rev, n = rev, 0
		cw = repodata.NewWriter(&buf, subdir)
		return nil
	}
	row := func(c *rows.Classic) error {
		if filter != nil && !filter(c.Name) {
			return nil
		}
		fn, err := condapkg.ParseFileName(c.File)
		if err != nil {
			return err
		}
		rec, err := condapkg.ParseRecord(c.JSON)
		if err != nil {
			return err
		}
		n++
		return cw.Add(fn.Type, c.File, rec.ClassicJSON())
	}
	if err := st.ClassicRecords(ctx, repoID, subdir, begin, row); err != nil {
		return rendering{}, err
	}
	if cw == nil {
		_ = begin(rows.Revision{})
	}
	if n == 0 && subdir != noarch {
		return rendering{rev: r.rev}, nil
	}
	if err := cw.Close(); err != nil {
		return rendering{}, err
	}
	r.body, r.found = buf.Bytes(), true
	return r, nil
}

// keyETag is the strong validator of an index: a hash of its rendition's key, and of its body when the caller's read decided its rows.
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

// indexHeaders are the headers of an index's answer, its 304 included; an index no validator names (etag "") carries none.
func indexHeaders(w http.ResponseWriter, etag string, changed time.Time) {
	h := w.Header()
	if etag != "" {
		h.Set("ETag", etag)
	}
	h.Set("Cache-Control", indexCacheControl)
	if !changed.IsZero() {
		h.Set("Last-Modified", changed.UTC().Format(http.TimeFormat))
	}
}

func notModified(w http.ResponseWriter, etag string, changed time.Time) error {
	indexHeaders(w, etag, changed)
	w.WriteHeader(http.StatusNotModified)
	return nil
}

func writeIndex(w http.ResponseWriter, method, media string, body []byte, etag string, changed time.Time) error {
	indexHeaders(w, etag, changed)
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
