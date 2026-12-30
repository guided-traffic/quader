package helm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/index"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
	"github.com/guided-traffic/quader/internal/qname"
)

// RenderVersion is the version of the index's rendering: it is part of the rendition's key and its ETag, and rises when the bytes of an
// index from the same rows change.
const RenderVersion = 1

// The answer of an index (R-HELM-006): YAML (RFC 9512), revalidated on every use, since it changes with every commit.
const (
	mediaIndex        = "application/yaml"
	indexCacheControl = "private, max-age=0, must-revalidate"
)

// filterBatch is how many rows an index decides at once (PathsDecision): a batch closes at a chart's boundary, so that a chart's versions
// are sorted together, and holds whole charts only.
const filterBatch = 512

// handleIndex is GET and HEAD of `index.yaml` of a local repository (R-HELM-006, R-HELM-007): rendered from the repository's live rows,
// keyed by its revision, filtered by what the caller may read.
//
//	read scope ─▶ revision (one indexed query) ─▶ key ─▶ If-None-Match? 304 ─▶ rendition cache? ─▶ else render: PathsDecision ─▶ rows, decided by the batch ─▶ Writer
//
// A caller who reads the whole repository gets the rendition every such caller gets: its ETag is a hash of the key, so a 304 costs the
// revision's query alone. A caller whose read depends on the chart renders on every request, dated by the entries it sees, and its ETag
// is the key's without the revision with the body's digest, so that it moves with what that caller sees and nothing else (Q-HELM-30,
// Q-HELM-44).
func (f *Format) handleIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.RepoRef().Class {
	case formats.Remote:
		return f.handleRemoteIndex(ctx, rq, w)
	case formats.Virtual:
		return f.handleVirtualIndex(ctx, rq, w)
	}
	scope, all, err := indexReader(ctx, rq)
	if err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	links := rq.Host.Links(rq)
	key := formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: fileIndex + "@" + contextPath(links.Repository()), Encoding: "identity", BaseURL: links.Base(),
		Endpoint: rq.Endpoint.Name, Exposure: rq.Endpoint.ExposureFingerprint, Settings: strconv.FormatInt(rq.Repo.Version, 10),
		RenderVersion: RenderVersion,
	}
	source := func(begin func(rows.Revision) error, row func(*rows.IndexRow) error) error {
		return st.IndexRows(ctx, rq.RepoRef().ID, begin, row)
	}
	return serveIndex(ctx, rq, w, st, key, source, contextPath(links.Repository()), scope, all)
}

// indexReader decides a caller's read of the index of a local or a remote repository (R-HELM-006, Q-HELM-43): all is true for a caller
// who reads every chart, whose index is the rendition every such caller gets. A caller whose read depends on the chart passes too: its
// grants name charts and no index, so its read is decided on the repository, where any grant of it holds (R-AUTHZ-005), and the
// rendering lists the charts it reads. A caller who reads no chart gets the refusal the read of the index's path gets (the challenge for
// the anonymous caller, 404 for another). Every caller's read is decided once without a package: the index draws on every chart, so it
// belongs to none (R-BAS-081). scope is the caller's read scope, which seals what a key says of its reads.
func indexReader(ctx context.Context, rq *formats.Request) (scope formats.ReadScope, all bool, err error) {
	scope, err = rq.Host.Resolver().ReadScope(ctx, rq, []qname.Repo{rq.Repo.Name})
	if err != nil {
		return nil, false, err
	}
	read := []formats.Action{formats.ActionRead}
	switch scope.Shape(rq.Repo.Name) {
	case formats.ReadAll:
		all = true
	case formats.ReadRows:
		return scope, false, rq.Host.Authorize(ctx, rq, formats.Target{Actions: read})
	}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: fileIndex, Actions: read}); err != nil {
		return nil, false, err
	}
	if !all {
		return nil, false, errs.NotFoundBecause("the caller reads no chart of the repository")
	}
	return scope, true, nil
}

// indexSource reads the rows of an index in one snapshot: begin with their revision, then row for each version, by chart name.
type indexSource func(begin func(rows.Revision) error, row func(*rows.IndexRow) error) error

// serveIndex answers an index from its rendition, or renders it from source (R-HELM-006, R-HELM-013). all says that the caller reads
// every chart (indexReader): only such a caller's rendering is kept and served from the rendition cache.
func serveIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter, st Store, key formats.RenditionKey, source indexSource,
	ctxPath string, scope formats.ReadScope, all bool,
) error {
	if all {
		rev, err := st.Revision(ctx, key.Repo.ID)
		if err != nil {
			return err
		}
		key.RevSeq = formats.RevSeq(rev.Revision)
		now, known, err := answeredKey(ctx, rq, key, scope)
		if err != nil {
			return err
		}
		if known {
			etag := keyETag(now, nil)
			if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
				return notModified(w, etag, rev.ChangedAt)
			}
			if body, ok := rq.Host.Renditions().Get(now); ok {
				return writeIndex(w, rq.Method, body, etag, rev.ChangedAt)
			}
		}
	}
	r, err := renderIndex(ctx, rq, source, ctxPath, !all)
	if err != nil {
		return err
	}
	if !all {
		// The revision moves with every chart, the ones this caller may not read included: its validator and its time are what it sees.
		etag := bodyETag(key, r.body)
		if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
			return notModified(w, etag, r.newest)
		}
		return writeIndex(w, rq.Method, r.body, etag, r.newest)
	}
	// The rows carry the revision they were read at, which may be newer than the query above when a commit raced it: the rendering is
	// keyed and validated by its own.
	key.RevSeq = formats.RevSeq(r.rev.Revision)
	etag := keep(rq, key, r, scope)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return notModified(w, etag, r.rev.ChangedAt)
	}
	return writeIndex(w, rq.Method, r.body, etag, r.rev.ChangedAt)
}

// rendering is an index as renderIndex wrote it: its bytes, the revision its rows were read at, the latest upload time of the entries
// written and the decisions it was made under.
type rendering struct {
	body   []byte
	rev    rows.Revision
	newest time.Time
	charts chartAnswers
}

// renderIndex reads the index's rows in one snapshot and writes the index of those the caller may read: each chart's versions in
// R-HELM-004's order, a batch of whole charts decided at once. With byEntries the index's `generated` is the latest upload time of the
// entries written and not the revision's (Q-HELM-44). The decision is prepared before the rows are read (Host.PathsDecision) and then
// runs in memory, since the read holds a connection.
func renderIndex(ctx context.Context, rq *formats.Request, source indexSource, ctxPath string, byEntries bool) (*rendering, error) {
	var (
		buf   bytes.Buffer
		out   *rendering
		iw    *index.Writer
		batch []pending
	)
	decide, err := rq.Host.PathsDecision(ctx, rq, formats.ActionRead)
	if err != nil {
		return nil, err
	}
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		err := out.writeBatch(iw, batch, decide)
		batch = batch[:0]
		return err
	}
	begin := func(r rows.Revision) error {
		buf.Reset()
		batch = batch[:0]
		out = &rendering{rev: r}
		iw = index.NewWriter(&buf, index.Header{Generated: r.ChangedAt, ContextPath: ctxPath})
		return nil
	}
	row := func(r *rows.IndexRow) error {
		if len(batch) >= filterBatch && batch[len(batch)-1].name != r.Name {
			if err := flush(); err != nil {
				return err
			}
		}
		e, err := entryOf(r)
		if err != nil {
			return err
		}
		batch = append(batch, e)
		return nil
	}
	if err := source(begin, row); err != nil {
		return nil, err
	}
	if out == nil {
		// A port that found no revision row and called nothing: the empty index.
		_ = begin(rows.Revision{})
	}
	if err := flush(); err != nil {
		return nil, err
	}
	if byEntries {
		iw.Generated(out.newest)
	}
	if err := iw.Close(); err != nil {
		return nil, err
	}
	out.body = buf.Bytes()
	return out, nil
}

// pending is one row of a batch: the entry, and what orders it and decides it.
type pending struct {
	name string
	ver  version.Version
	path string
	e    index.Entry
}

// entryOf is the index's entry of one live row (R-HELM-007): the archive's Chart.yaml as stored with the version, its URL, digest and
// upload time.
func entryOf(r *rows.IndexRow) (pending, error) {
	var e index.Entry
	if err := json.Unmarshal(r.Chart, &e.Metadata); err != nil {
		return pending{}, errs.E(errs.Internal, errs.CodeInternal, "The stored facts of "+r.Name+" "+r.Display+" do not read.", errs.WithCause(err))
	}
	v, _ := version.Parse(r.Display)
	e.URL = index.ArchiveURL(r.Name, r.Display)
	if r.SHA256 != ([32]byte{}) {
		e.Digest = hex.EncodeToString(r.SHA256[:]) // a remote's entry without a digest states none (H-3300)
	}
	e.Created = r.UploadedAt
	return pending{name: r.Name, ver: v, path: ArchivePath(r.Name, r.Display), e: e}, nil
}

// writeBatch decides with decide the read of a batch's archives (R-AUTHZ-016: the index lists what the caller may read) and writes those
// allowed, each chart's versions in R-HELM-004's order.
func (r *rendering) writeBatch(iw *index.Writer, batch []pending, decide func(paths []string) ([]bool, error)) error {
	paths := make([]string, len(batch))
	for i := range batch {
		paths[i] = batch[i].path
	}
	allowed, err := decide(paths)
	if err != nil {
		return err
	}
	r.charts.note(paths, allowed)
	kept := make([]*pending, 0, len(batch))
	for i := range batch {
		if allowed[i] {
			kept = append(kept, &batch[i])
			if batch[i].e.Created.After(r.newest) {
				r.newest = batch[i].e.Created
			}
		}
	}
	// The rows come by name; within a chart, by R-HELM-004's order.
	slices.SortStableFunc(kept, func(a, b *pending) int {
		if c := strings.Compare(a.name, b.name); c != 0 {
			return c
		}
		return version.Order(a.ver, a.e.Created, b.ver, b.e.Created)
	})
	prev := ""
	for _, p := range kept {
		if p.name != prev {
			if err := iw.Chart(p.name); err != nil {
				return err
			}
			prev = p.name
		}
		if err := iw.Entry(&p.e); err != nil {
			return err
		}
	}
	return nil
}

// contextPath is `serverInfo.contextPath` (Q-HELM-8): the path of the repository's address on the host the request came to, without its
// trailing slash, from which the push plugin builds `<contextPath>/api/charts`.
func contextPath(repository string) string {
	p := repository
	if u, err := url.Parse(repository); err == nil {
		p = u.EscapedPath()
	}
	p = strings.TrimSuffix(p, "/")
	if p == "" {
		return "/"
	}
	return p
}

// keyETag is the strong validator of an index: a hash of its rendition's key, and of its body when the caller's read decided its rows.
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

// bodyETag is the validator of an index that is kept for no one: of its key and its bytes.
func bodyETag(k formats.RenditionKey, body []byte) string {
	sum := sha256.Sum256(body)
	return keyETag(k, sum[:])
}

// ifNoneMatch reports whether an If-None-Match header names etag, by the weak comparison RFC 9110 asks of it.
func ifNoneMatch(header, etag string) bool {
	for _, c := range strings.Split(header, ",") {
		c = strings.TrimSpace(c)
		if c == "*" || strings.TrimPrefix(c, "W/") == etag {
			return true
		}
	}
	return false
}

// indexHeaders are the headers of an index's answer, its 304 included (R-HELM-006).
func indexHeaders(w http.ResponseWriter, etag string, changed time.Time) {
	h := w.Header()
	h.Set("ETag", etag)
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

func writeIndex(w http.ResponseWriter, method string, body []byte, etag string, changed time.Time) error {
	indexHeaders(w, etag, changed)
	h := w.Header()
	h.Set("Content-Type", mediaIndex)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if method == http.MethodHead {
		return nil
	}
	_, err := w.Write(body)
	return err
}

// handleProv serves the provenance file of a chart archive as stored (R-HELM-008): text, with the archive's caching; a version without
// one answers 404, which `helm install --verify` reports.
func (f *Format) handleProv(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, file := rq.Params.Get(paramName), rq.Params.Get(paramArchive)
	a, ok := parseArchive(name, file)
	if !ok {
		return notFound(file + suffixProvenance)
	}
	p := dirCharts + "/" + name + "/" + file + suffixProvenance
	target := formats.Target{Package: name, Version: canonical(a.version), Path: p, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	switch rq.RepoRef().Class {
	case formats.Remote:
		return handleRemoteFile(ctx, rq, w, a, p)
	case formats.Virtual:
		return f.handleVirtualFile(ctx, rq, w, a, p)
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: p})
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return errs.NotFoundBecause("the repository holds no provenance file " + file + suffixProvenance)
	}
	return rq.Host.Items().Serve(ctx, rq, immutableWriter{w}, it, formats.ServeStored)
}

// deleted is ChartMuseum's answer of a removed version, which the push plugin and curl scripts read.
const deleted = `{"deleted":true}`

// handleDelete is DELETE <repo>api/charts/<name>/<version> (R-HELM-012), ChartMuseum's removal of a version: the caller's delete on the
// archive and its provenance file, then both removed in one transaction (a provenance file the version lacks is skipped). The hook writes
// the version's tombstone and raises the revision (OnItemsRemoved), so that the next index on any replica drops it. A version the
// repository does not hold live is 404; the answer of a removal is 200 `{"deleted": true}`.
func (f *Format) handleDelete(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if rq.Repo.Class == formats.Virtual {
		return errs.E(errs.MethodNotAllowed, errs.CodeMethodNotAllowed,
			"A virtual repository takes no removal: remove the version in the local repository that holds it.", errs.WithAllow(),
			errs.WithExtension("repositoryClass", string(rq.Repo.Class)))
	}
	name, given := rq.Params.Get(paramName), rq.Params.Get(paramVersion)
	ver := canonical(given)
	authorize := func(p string) error {
		return rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Version: ver, Path: p, Actions: []formats.Action{formats.ActionDelete}})
	}
	// The address's own archive path first, so that nothing about the version is told to a caller who may not delete there.
	if err := authorize(ArchivePath(name, given)); err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	repo := rq.RepoRef()
	row, found, err := st.Version(ctx, nil, repo.ID, name, ver)
	if err != nil {
		return err
	}
	if !found || row.State != rows.StateLive {
		return noVersion(name, given)
	}
	// The paths of the stored version: the version as its Chart.yaml writes it names them.
	archivePath := ArchivePath(row.Name, row.Display)
	paths := []string{archivePath, archivePath + suffixProvenance}
	for _, p := range paths {
		if err := authorize(p); err != nil {
			return err
		}
	}
	target := formats.Target{Package: name, Version: ver, Path: archivePath, Actions: []formats.Action{formats.ActionDelete}}
	err = rq.Host.Write(ctx, rq, func(tx formats.Tx, pw formats.PackageWriter) error {
		// The package row lock first; the version is read again after it.
		if _, _, err := pw.EnsureLocked(ctx, repo, name, name); err != nil {
			return err
		}
		if err := pw.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
			return err
		}
		row, found, err := st.Version(ctx, tx, repo.ID, name, ver)
		if err != nil {
			return err
		}
		if !found || row.State != rows.StateLive {
			return noVersion(name, given)
		}
		return pw.DeleteItems(ctx, repo, paths...)
	})
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Content-Length", strconv.Itoa(len(deleted)))
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, deleted)
	return nil
}

func noVersion(name, given string) error {
	return errs.NotFoundBecause("the repository holds no version " + given + " of " + name)
}
