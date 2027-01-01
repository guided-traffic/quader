package conda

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
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
)

// RenderVersion is the version of the indexes' rendering: it is part of a rendition's key and its ETag, and rises when the bytes of an
// index from the same rows change.
const RenderVersion = 3

// The answers of the indexes (R-CONDA-006, R-CONDA-007): revalidated on every use, since they change with every commit.
const (
	indexCacheControl = "private, max-age=0, must-revalidate"
	mediaShardIndex   = "application/octet-stream"
	mediaRepodata     = "application/json"
	mediaRepodataZst  = "application/zstd"
)

// rendering is a shard index rendered for one caller: its bytes and the revision of the rows it was read from. found is false for a
// subdir that lists nothing other than noarch, whose index is 404 (R-CONDA-006).
type rendering struct {
	body  []byte
	rev   rows.Revision
	found bool
}

// handleShardIndex is GET and HEAD of `<subdir>/repodata_shards.msgpack.zst` of a local repository (R-CONDA-006, R-CONDA-010): the
// current shards' names and hashes, rendered at the request, keyed by the repository's revision and filtered by what the caller reads.
func (f *Format) handleShardIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.RepoRef().Class {
	case formats.Remote:
		return f.handleRemoteShardIndex(ctx, rq, w)
	case formats.Virtual:
		return f.handleVirtualShardIndex(ctx, rq, w)
	}
	x, err := f.openIndex(ctx, rq, w, mediaShardIndex)
	if err != nil || x == nil {
		return err
	}
	defer x.release()
	r, err := renderShardIndex(ctx, x.st, rq.RepoRef().ID, x.cp.subdir, x.read)
	switch {
	case err != nil:
		return err
	case !r.found:
		return notFound(x.cp.path())
	}
	// The rows carry the revision they were read at, which may be newer than openIndex's query when a commit raced it: the rendering of the
	// whole repository is keyed and validated by its own.
	x.at(r.rev)
	return x.whole(r.body, true)
}

// handleRepodata is GET and HEAD of `<subdir>/repodata.json` and `<subdir>/repodata.json.zst` of a local repository (R-CONDA-007,
// R-CONDA-010): the live records written by the streaming writer, the `.zst` the same bytes compressed (index_classic.go).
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
	x, err := f.openIndex(ctx, rq, w, media)
	if err != nil || x == nil {
		return err
	}
	defer x.release()
	return x.classic(ctx, f.bounds.HeldIndex)
}

// indexAnswer is a request of a local repository's index that openIndex did not answer: what its rendering needs.
type indexAnswer struct {
	rq    *formats.Request
	w     http.ResponseWriter
	st    Store
	cp    condaPath
	media string
	// key names the rendering of a caller who reads the whole repository (all); read is what any other caller reads, whose index is named by
	// its bytes. changed is the time the index states: when the rows of the key's revision changed, else the newest of what read shows.
	key     formats.RenditionKey
	all     bool
	read    *namesRead
	changed time.Time
	// revision is the one the rows of the index are read at.
	revision int64
}

// release gives back what the caller's filter holds, once the answer ended.
func (x *indexAnswer) release() {
	if x.read != nil {
		x.read.release()
	}
}

// openIndex answers a request of an index from its validator or its rendition, or says what to render, nil for an answered one
// (R-CONDA-010):
//
//	reads all? ─▶ revision (one indexed query) ─▶ key ─▶ If-None-Match? 304 ─▶ rendition cache? ─▶ else render
//	└ reads by package ─▶ the caller's filter (the subdir's live files, PathsAllowed) ─▶ render, ETag of the bytes
//
// A caller who reads the whole repository gets the rendition every such caller gets: its ETag is a hash of the key, so a 304 costs the
// revision's query alone. A caller whose read depends on the package renders on every request (Q-CONDA-37): its ETag is that of its bytes
// (contentETag), its dates those of the newest shard shown, and both move with what that caller sees alone (R-EP-018).
func (f *Format) openIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter, media string) (*indexAnswer, error) {
	cp, ok := parsePath(rq.Path.Path)
	if !ok {
		return nil, notFound(rq.Path.Path)
	}
	all, _, err := readAccess(ctx, rq, cp.path())
	if err != nil {
		return nil, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	x := &indexAnswer{rq: rq, w: w, st: st, cp: cp, media: media, all: all, key: formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: cp.path(), Encoding: "identity", Endpoint: rq.Endpoint.Name, Exposure: rq.Endpoint.ExposureFingerprint,
		Settings: strconv.FormatInt(rq.Repo.Version, 10), RenderVersion: RenderVersion,
	}}
	if !all {
		if x.read, err = f.callerFilter(ctx, rq, st, cp.subdir); err != nil {
			return nil, err
		}
		x.changed = x.read.newest
		return x, nil
	}
	rev, err := st.Revision(ctx, x.key.Repo.ID)
	if err != nil {
		return nil, err
	}
	x.at(rev)
	if x.unchanged(keyETag(x.key)) {
		return nil, x.notModified(keyETag(x.key))
	}
	if body, ok := rq.Host.Renditions().Get(x.key); ok {
		return nil, writeIndex(w, rq.Method, media, body, keyETag(x.key), x.changed)
	}
	return x, nil
}

// at says the revision the index is rendered from, which names and dates the whole repository's alone.
func (x *indexAnswer) at(rev rows.Revision) {
	x.revision = rev.Revision
	if x.all {
		x.key.RevSeq, x.changed = formats.RevSeq(rev.Revision), rev.ChangedAt
	}
}

func (x *indexAnswer) unchanged(etag string) bool {
	return ifNoneMatch(x.rq.Header.Get("If-None-Match"), etag)
}

func (x *indexAnswer) notModified(etag string) error { return notModified(x.w, etag, x.changed) }

// whole answers with an index held whole, and keeps it as the rendition of its key when keep and the caller reads the whole repository.
func (x *indexAnswer) whole(body []byte, keep bool) error {
	etag := ""
	if x.all {
		etag = keyETag(x.key)
		if keep {
			x.rq.Host.Renditions().Put(x.key, body)
		}
	} else {
		etag = contentETag(body)
	}
	if x.unchanged(etag) {
		return x.notModified(etag)
	}
	return writeIndex(x.w, x.rq.Method, x.media, body, etag, x.changed)
}

// renderShardIndex writes the shard index of a subdir (R-CONDA-006): the names the caller reads (nil: every name) with their current shards'
// hashes, created_at the revision's time, for such a caller the newest shard's it is shown. A subdir other than noarch without a name is
// not found.
func renderShardIndex(ctx context.Context, st Store, repoID int64, subdir string, read *namesRead) (rendering, error) {
	var r rendering
	shards := map[string][32]byte{}
	begin := func(rev rows.Revision) error {
		r.rev = rev
		clear(shards)
		return nil
	}
	entry := func(e rows.ShardEntry) error {
		if read == nil || read.reads(e.Name) {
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
	created := r.rev.ChangedAt
	if read != nil {
		created = read.newest
	}
	body, err := repodata.WriteShardIndex(repodata.ShardIndex{Info: repodata.IndexInfo{Subdir: subdir, CreatedAt: created}, Shards: shards})
	if err != nil {
		return rendering{}, err
	}
	r.body, r.found = body, true
	return r, nil
}

// noarch is the subdir every channel has, empty or not (R-CONDA-006, R-CONDA-007).
const noarch = "noarch"

// keyETag is the strong validator of an index that is the same for every caller of its rendition's key: a hash of that key.
func keyETag(k formats.RenditionKey) string {
	h := sha256.New()
	for _, s := range []string{
		strconv.FormatInt(k.Repo.ID, 10), strconv.FormatInt(int64(k.RevSeq), 10), k.Variant, k.Encoding, k.BaseURL, k.Endpoint, k.Exposure,
		k.ReadSet, k.Settings, strconv.Itoa(k.RenderVersion),
	} {
		_, _ = io.WriteString(h, s)
		_, _ = h.Write([]byte{0})
	}
	return `"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`
}

// contentETag is the strong validator of an index made for one caller, in every class of repository: a hash of its bytes alone, so that it
// stays while they do and tells of nothing else (Q-CONDA-60750).
func contentETag(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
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
