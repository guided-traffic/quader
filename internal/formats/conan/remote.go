package conan

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The class remote (R-CONAN-017 to R-CONAN-019): every route maps to the same path below the upstream's URL. The engine owns the periods,
// the collapsing of fetches, the negative cache, the credential and the egress rules; this adapter is what Conan adds.
//
//	the JSON answers, metadata/ files ─▶ documents of the metadata period (documents.go)
//	a file of a revision              ─▶ BeforeArtifact: the revision's time and manifest first ─▶ one fetch, X-Checksum-Sha256 checked as
//	                                     it passes ─▶ InspectFill: the file held to its revision ─▶ OnCommit: the rows (fill.go)
//	v2/conans/search?q=               ─▶ a query passed through, kept 60 s (query.go)

// The defaults of a remote's periods: ConanCenter's own max-age of latest and revisions [V-live], for an absence as well.
const (
	remoteMetadataTTL = 300
	remoteNotFoundTTL = 300
)

// maxDocumentBytes bounds a document held in memory: a file below metadata/, a build log for one. A JSON answer has a bound of its own
// (document.maxBytes).
const maxDocumentBytes = 16 << 20

// headerSHA256 is the SHA-256 an upstream states of a file it answers with, as ConanCenter does [V-live].
const headerSHA256 = "X-Checksum-Sha256"

// remoteFacts are the descriptor rows of the class remote (R-CONAN-001, R-CONAN-017 to R-CONAN-020).
func remoteFacts(d *formats.Descriptor) {
	metadataTTL, notFoundTTL := remoteMetadataTTL, remoteNotFoundTTL
	d.Classes = append(d.Classes, formats.Remote)
	// A file is answered from the remote engine's answer and held to its revision's manifest, which one that is passed through brings with
	// its request (passed_manifest.go), so the remote can pass it through (R-REPO-044, Q-REPO-595).
	d.PassThrough = true
	d.UpstreamPresets = upstreamPresets()
	d.ProbePath = pathPing
	d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
	d.MaxDocumentBytes = maxDocumentBytes
	// No list of Conan's API names a digest of a file; the revision is the format's own check (R-CONAN-018).
	d.ChecksumRequireUnsupported = true
	d.Probes = []formats.ProbeRoute{{Route: routeRecipeFile, Method: http.MethodHead, What: "a HEAD of a recipe revision's conanfile.py"}}
	d.Catalogue = formats.CatalogueDeclaration{Lookup: true, Search: true, NoLevels: noLevels}
	d.VersionCanon = versionCanon{}
	// The files of a recipe and of a binary that one caller fetches at once for a version (R-OPS-049).
	d.DownloadUnit = formats.DownloadUnitVersion
	// A fill of a document raises no package row, so it signals the merges of virtual repositories itself (R-REPO-020).
	d.NotifyAreas = []string{catalog.MetadataChangedArea}
}

// Remote returns the format's remote adapter.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter    = remoteAdapter{}
	_ formats.VersionLister    = remoteAdapter{}
	_ formats.RevisionDeletion = remoteAdapter{}
)

// UpstreamRequest maps a document's path and a file's stored path to the path a client asks for them at, below the upstream's URL, and
// the document that stands for a package to the recipe search of its name (Q-CONAN-62).
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	target := p.Path
	if name, ok := packageSearch(p); ok {
		return upstreamGet(ctx, rc, pathSearch, searchOfName(name))
	}
	if l, ok := parseStored(p.Path); ok {
		target = l.client(l.file)
	} else if _, ok := documentOf(p); !ok {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "A Conan remote is asked for a reference's answers and a revision's files only.")
	}
	return upstreamGet(ctx, rc, target, nil)
}

// UpstreamQuery passes the recipe search through (R-CONAN-019).
func (remoteAdapter) UpstreamQuery(ctx context.Context, rc formats.RemoteContext, q formats.Query) (*http.Request, error) {
	if q.Path.Path != pathSearch {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "conan: the recipe search is the one query of a remote")
	}
	return upstreamGet(ctx, rc, pathSearch, q.Params)
}

func upstreamGet(ctx context.Context, rc formats.RemoteContext, target string, params url.Values) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "conan: the remote has no upstream URL")
	}
	u, err := upstreamurl.Path(rc.Upstream, target)
	if err != nil {
		return nil, err
	}
	u.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return req, nil
}

// AcceptResponse refuses a JSON answer that announces more than its bound before a byte is read, and holds a file to the SHA-256 the
// answer states of it.
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	if d, ok := documentOf(p); (ok && d.json() || p.Path == pathSearch) && resp.ContentLength > d.maxBytes() {
		return answerTooLarge(resp.ContentLength, d.maxBytes())
	}
	if _, ok := parseStored(p.Path); !ok || resp.Body == nil {
		return nil
	}
	if want, err := hex.DecodeString(strings.TrimSpace(resp.Header.Get(headerSHA256))); err == nil && len(want) == sha256.Size {
		resp.Body = &statedBody{rc: resp.Body, h: sha256.New(), want: want}
	}
	return nil
}

// statedBody passes a file through and fails at its end when its SHA-256 is not the one the answer stated.
type statedBody struct {
	rc   io.ReadCloser
	h    hash.Hash
	want []byte
}

func (b *statedBody) Read(p []byte) (int, error) {
	n, err := b.rc.Read(p)
	b.h.Write(p[:n])
	if err == io.EOF && !bytes.Equal(b.h.Sum(nil), b.want) {
		return n, errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch,
			"The upstream's file does not have the SHA-256 its answer states; it is not stored.")
	}
	return n, err
}

func (b *statedBody) Close() error { return b.rc.Close() }

// ExpectsType declares the protocol's types, so that a web page in their place is seen as one: JSON for an answer, bytes or a text for a
// file. A file below metadata/ may be anything.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	t := strings.ToLower(strings.TrimSpace(strings.Split(mediaType, ";")[0]))
	if d, ok := documentOf(p); ok && d.json() || p.Path == pathSearch {
		switch t {
		case mediaJSON, "text/json", "text/plain", "application/octet-stream", "binary/octet-stream":
			return true
		}
		return false
	}
	l, ok := parseStored(p.Path)
	if !ok {
		return false
	}
	if l.kind() == fileMetadata {
		return true
	}
	switch t {
	case "text/plain", "text/x-python", "application/x-python", "application/octet-stream", "binary/octet-stream", "application/gzip",
		"application/x-gzip", "application/x-tar", "application/x-gtar", "application/x-compressed-tar", "application/x-xz",
		"application/zstd", "application/x-zstd":
		return true
	}
	return false
}

// docFill is a JSON document's fill data: the document and what it says.
type docFill struct {
	d document
	a docAnswer
}

// PrepareFill reads a fetched JSON answer before it is stored: one that is none of its path's is 502, and the document stored before stays.
// The parse's work memory is charged to the replica's memory guard first.
func (remoteAdapter) PrepareFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	d, ok := documentOf(p)
	switch {
	case !ok:
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "conan: the path is no document of a remote")
	case !d.json():
		return formats.Prepared{}, nil
	case size > d.maxBytes():
		return formats.Prepared{}, answerTooLarge(size, d.maxBytes())
	}
	release, err := workmem.Charge(ctx, 3*size)
	if err != nil {
		return formats.Prepared{}, err
	}
	defer release()
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return formats.Prepared{}, err
	}
	a, err := readAnswer(d, doc)
	if err != nil {
		return formats.Prepared{}, err
	}
	if err := workmem.Hold(ctx, a.cost()); err != nil {
		return formats.Prepared{}, err
	}
	return formats.Prepared{Data: &docFill{d: d, a: a}}, nil
}

// OnFill records what a stored latest or revisions says of the revisions the upstream lists (upstream_revisions.go), and announces a JSON
// answer whose bytes changed to the merges of virtual repositories.
func (remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	fill, ok := ev.Prepared.Data.(*docFill)
	if !ok {
		return formats.FillByFetchTime, nil
	}
	if err := recordListed(ctx, tx, ev, fill); err != nil {
		return formats.FillByFetchTime, err
	}
	if ev.Packages == nil || ev.StoredAt.After(ev.FetchedAt) || ev.Digest == ev.StoredDigest {
		return formats.FillByFetchTime, nil
	}
	return formats.FillByFetchTime, ev.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(ev.Repo.ID, fill.d.l.ref.Name))
}

// Rewrite returns the stored document unchanged: no JSON answer of the upstream is served as it came, the handlers render it anew with what
// the remote holds beside it (documents.go).
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	return doc, nil
}

// ListedVersions implements [formats.VersionLister] (R-REPO-079): the recipe revisions of a reference say that the upstream has the
// version, and nothing of another; a revisions answer that lists none says that the upstream has the version no longer (Q-CONAN-78). A
// version some of whose revisions the upstream dropped keeps no mark: each of those carries its own (upstream_revisions.go).
func (remoteAdapter) ListedVersions(_ formats.Path, _ string, data any) (formats.VersionListing, bool) {
	fill, ok := data.(*docFill)
	if !ok || !fill.d.ofVersion() {
		return formats.VersionListing{}, false
	}
	ref := fill.d.l.ref
	version := ref.VersionText()
	if len(fill.a.revisions) == 0 {
		return formats.VersionListing{Packages: []formats.ListedPackage{{
			Name: ref.Name, Covers: func(v string) bool { return v == version },
		}}}, true
	}
	return formats.VersionListing{
		Packages: []formats.ListedPackage{{Name: ref.Name, Versions: []string{version}}}, Partial: true,
	}, true
}

// DeletedVersions implements [formats.VersionLister]: the upstream's 404 of a reference's latest or revisions is the version's deletion.
func (remoteAdapter) DeletedVersions(p formats.Path, _ string) (string, string, bool) {
	d, ok := documentOf(p)
	if !ok || !d.ofVersion() {
		return "", "", false
	}
	return d.l.ref.Name, d.l.ref.VersionText(), true
}

// ofVersion tells the documents that stand for a version, latest and revisions of its recipe.
func (d document) ofVersion() bool {
	return (d.kind == docLatest || d.kind == docRevisions) && d.l.isRecipe()
}

// ProbeContent implements [formats.RemoteAdapter] (R-REPO-065): a probe of a recipe revision is every recipe file of it, by its files
// answer, so that a download ahead stores what a mirror pass stores of the version, conan_sources.tgz among them (Q-CONAN-61); a probe
// whose revision the upstream does not list is its own files.
func (remoteAdapter) ProbeContent(ctx context.Context, u discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	if len(p.Files) == 0 {
		return nil, nil
	}
	l, ok := parseStored(p.Files[0].Path)
	if !ok || !l.isRecipe() {
		return formats.ProbeFiles(p), nil
	}
	files, found, err := recipeFiles(ctx, u, l)
	if err != nil || !found || len(files) == 0 {
		return formats.ProbeFiles(p), err
	}
	items := make([]discover.Item, len(files))
	for i, f := range files {
		items[i] = discover.Item{Version: p.Version, Path: f}
	}
	return items, nil
}

// versionCanon is the format's version canon (remote-curation.md R-CUR-006): a reference without its name, as Quader names a version.
type versionCanon struct{}

// Canonical implements [catalog.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) {
	r, err := refs.ParseVersionText("any", strings.TrimSpace(v))
	if err != nil {
		return "", false
	}
	return r.VersionText(), true
}
