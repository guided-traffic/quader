package conda

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The remote class (formats/conda.md R-CONDA-012 to R-CONDA-014). The remote engine owns the request path, the freshness, the collapsing
// of fetches, the negative cache and the circuit (repositories-and-proxy.md R-REPO-025 to R-REPO-031); this file is what Conda adds to
// it. The upstream's documents are stored as they came and its shards and package files as items:
//
//	GET <subdir>/repodata_shards.msgpack.zst ─▶ the stored shard index (fresh 1,200 s), its bases rewritten to "" (Q-CONDA-8) and
//	                                           its channel_relations left out (Q-CONDA-83)
//	GET <subdir>/<hex>.msgpack.zst          ─▶ an item from <shards base><hex>.msgpack.zst, held to <hex> and to the one name the index
//	                                           gives it (Q-CONDA-42)
//	GET <subdir>/repodata.json[.zst]        ─▶ the stored repodata.json.zst (else repodata.json), served as stored or decompressed while it
//	                                           is sent (Q-CONDA-9); one that names channel_relations as a copy without them (Q-CONDA-84)
//	GET <subdir>/<file>                     ─▶ an item from <base><file>, held to the sha256 and size of its record in the name's shard,
//	                                           else the classic index; a file no record names is stored and marked (Q-CONDA-10)
//	GET terms.json                          ─▶ the stored document, as it came (Q-CONDA-13)
//
// Where an artifact's upstream address and its checks come from the stored indexes, the gate (BeforeArtifact) reads them and hands them
// to the fetch it lets through (pendingFetches), so the format's UpstreamRequest and InspectFill read what the gate read (Q-CONDA-40).

// MaxDocumentBytes bounds a remote's stored documents (R-CONDA-001): conda-forge's linux-64 repodata.json.zst is 62 MB [V-live], its
// plain repodata.json 484 MB, which a remote never fetches when the .zst exists. proxy.max_metadata_bytes bounds them too.
const MaxDocumentBytes = 256 << 20

// The bounds of what a remote reads into memory (Q-CONDA-40): a shard index or a shard decompressed, terms.json as it came.
const (
	// maxShardBytes is what a shard index or a shard decompresses to at most: conda-forge's largest index, noarch's, is 998,863 bytes
	// compressed for 24,416 names [V-live].
	maxShardBytes = 64 << 20
	// maxTermsBytes bounds terms.json.
	maxTermsBytes = 1 << 20
)

// The periods of a remote (Q-CONDA-12): an index is fresh for 1,200 s, the max-age conda-forge sends [V-live]; an absence is remembered
// 600 s.
const (
	remoteMetadataTTL = 1200
	remoteNotFoundTTL = 600
)

// FileTerms is a channel's terms of service, which conda's terms plugin asks of every channel (R-CONDA-013, Q-CONDA-13).
const FileTerms = "terms.json"

// remoteFacts are the descriptor's rows of the class remote (R-CONDA-001).
func remoteFacts(d *formats.Descriptor) {
	metadataTTL, notFoundTTL := remoteMetadataTTL, remoteNotFoundTTL
	d.Classes = append(d.Classes, formats.Remote)
	// The upstream test reads a channel's noarch classic index, which every channel has (CEP-26), and cuts it at the probe's bound.
	d.ProbePath = noarch + "/" + FileRepodata
	d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
	// A record's sha256 binds its file, and a shard's name its bytes: a fill that disagrees answers 502 and stores nothing (R-CONDA-012,
	// R-CONDA-014).
	d.ChecksumAlwaysVerified, d.VerifyAnnouncedDigests = true, true
	d.MaxDocumentBytes = MaxDocumentBytes
	// A HEAD of a package file names that file (R-REPO-065): a version of conda is many builds in many subdirs, of which a client
	// installs one, so the probe downloads the file it names and leaves the others (ADR-552).
	d.Probes = []formats.ProbeRoute{{Route: routeFileGet, Method: http.MethodHead, What: "a HEAD of a package file", File: true}}
	d.DownloadUnit = formats.DownloadUnitVersion // a package file is one download
	// The upstream catalogue: the search over the names of the indexes, the lookup by exact name, no levels (R-CONDA-016); catalogue.go.
	d.Catalogue = formats.CatalogueDeclaration{Lookup: true, Search: true, NoLevels: noLevels}
	d.VersionCanon = versionCanon{} // the version as written, ordered by conda's VersionOrder (R-CONDA-003)
	d.UpstreamPresets = upstreamPresets()
}

// versionCanon is the format's version canon (remote-curation.md R-CUR-006): a version is compared as written (CEP-26 allows no capital
// letter), so its canonical form is itself, and a string conda's order does not read is no version.
type versionCanon struct{}

// Canonical implements [catalog.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) {
	if _, err := version.Parse(v); err != nil {
		return "", false
	}
	return v, true
}

// Remote returns the format's remote adapter.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

// remoteAdapter embeds the defaults of the contract: Conda passes no query through to an upstream.
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter   = remoteAdapter{}
	_ formats.DigestAddressed = remoteAdapter{}
	_ formats.FillInspector   = remoteAdapter{}
	_ formats.FillStreamer    = remoteAdapter{}
)

// fetch is what the stored shard index says of an artifact a remote fetches: where its upstream keeps it, and what it is held to.
type fetch struct {
	// base and shardsBase are the index's base_url and shards_base_url as it names them (CEP-15, CEP-16); "" is the subdir's own
	// directory upstream.
	base, shardsBase string
	// owners are the names the index gives a shard's hash: one, whose records the shard must hold (Q-CONDA-42).
	owners []string
	// record is what a package file is held to.
	record fileRecord
}

// fileRecord is a package file's record as its upstream's index lists it (R-CONDA-014).
type fileRecord struct {
	// listed is false for a file no record of the upstream's indexes names, or names without a sha256: stored unverified and marked.
	listed bool
	sha256 [32]byte
	// size is the record's size, -1 when it names none.
	size int64
}

// pendingFetches hands what the gate read of the stored indexes (BeforeArtifact) to the fetch it lets through (Q-CONDA-40): the engine
// calls the gate and then, on the same replica, UpstreamRequest and InspectFill of that fetch, for a client's request and a background
// fill alike, and only the gate is given the request. An entry is keyed by the repository and the path and kept pendingTTL, the longest a
// fetch of one file may take; at most maxPending are kept, so a replica holds a few megabytes at most.
type pendingFetches struct {
	mu sync.Mutex
	m  map[pendingKey]pendingEntry
}

type pendingKey struct{ repo, path string }

type pendingEntry struct {
	f  fetch
	at time.Time
}

const (
	pendingTTL = time.Hour
	maxPending = 10_000
)

// put records what the gate read for the fetch of path in repo.
func (p *pendingFetches) put(repo, path string, f fetch) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.m == nil {
		p.m = map[pendingKey]pendingEntry{}
	}
	if len(p.m) >= maxPending {
		now := time.Now()
		for k, e := range p.m {
			if now.Sub(e.at) > pendingTTL || len(p.m) >= maxPending {
				delete(p.m, k)
			}
		}
	}
	p.m[pendingKey{repo, path}] = pendingEntry{f: f, at: time.Now()}
}

// get is what the gate read for the fetch of path in repo; ok is false when it read nothing within pendingTTL.
func (p *pendingFetches) get(repo, path string) (fetch, bool) {
	if p == nil {
		return fetch{}, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	e, ok := p.m[pendingKey{repo, path}]
	if !ok || time.Since(e.at) > pendingTTL {
		return fetch{}, false
	}
	return e.f, true
}

// pendingOf is what the gate read for the fetch of p by the remote rc.
func (a remoteAdapter) pendingOf(rc formats.RemoteContext, p formats.Path) (fetch, bool) {
	if rc.Repo == nil {
		return fetch{}, false
	}
	return a.f.pending.get(rc.Repo.ID, p.Path)
}

// UpstreamRequest maps a stored path to its upstream request (R-CONDA-012): an index and terms.json at the same path below the
// upstream's URL, a shard below the index's shards base and a package file below its base, each resolved against the index's URL; a
// fetch without a base names the subdir's own directory.
func (a remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "conda: the remote has no upstream URL")
	}
	var u *url.URL
	var err error
	cp, ok := parsePath(p.Path)
	switch {
	case p.Path == FileTerms:
		u, err = upstreamurl.Path(rc.Upstream, FileTerms)
	case !ok:
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The upstream of a Conda remote is asked for a channel's documents, shards and package files only.")
	case cp.kind == kindShard:
		f, _ := a.pendingOf(rc, p)
		u, err = belowBase(rc.Upstream, cp.subdir, f.shardsBase, hex.EncodeToString(cp.hash[:])+shardExt)
	case cp.kind == kindFile:
		f, _ := a.pendingOf(rc, p)
		u, err = belowBase(rc.Upstream, cp.subdir, f.base, cp.file.String())
	default:
		u, err = upstreamurl.Path(rc.Upstream, p.Path)
	}
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return req, nil
}

// belowBase is the address of file below a base of a subdir's shard index (CEP-15, CEP-16): base resolved against the index's URL, a
// directory; "" is the subdir's directory below the upstream's URL. A base that is no http or https URL is 502. The engine holds the
// address to the remote's hosts: one on a host its extraHosts does not name is refused (R-REPO-038).
func belowBase(up *url.URL, subdir, base, file string) (*url.URL, error) {
	dir, err := upstreamurl.Dir(up, subdir)
	if err != nil {
		return nil, err
	}
	if base != "" {
		ref, err := url.Parse(base)
		if err != nil {
			return nil, badBase(base)
		}
		dir = dir.ResolveReference(ref)
		if dir.Scheme != "https" && dir.Scheme != "http" || dir.Host == "" {
			return nil, badBase(base)
		}
	}
	return upstreamurl.Join(dir, file)
}

func badBase(base string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
		"The upstream's shard index names a base the remote cannot fetch from: "+strconv.Quote(truncate(base, 200))+".")
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// tooLarge is the 502 of a document or a shard above its bound: nothing is stored, the stored copy stays.
func tooLarge(what string, max int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"The upstream's "+what+" is larger than "+strconv.FormatInt(max>>20, 10)+" MiB, the most a Conda remote reads.")
}

// AcceptResponse refuses a document or a shard that announces more than its bound before a byte is read; one of unknown length is held
// to the bound as it arrives.
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	if resp.StatusCode != http.StatusOK || resp.ContentLength < 0 {
		return nil
	}
	cp, ok := parsePath(p.Path)
	switch {
	case p.Path == FileTerms && resp.ContentLength > maxTermsBytes:
		return tooLarge(FileTerms, maxTermsBytes)
	case !ok, cp.kind == kindFile:
		return nil
	case cp.kind == kindShard && resp.ContentLength > maxShardBytes:
		return tooLarge("shard", maxShardBytes)
	case resp.ContentLength > MaxDocumentBytes:
		return tooLarge(pathBase(p.Path), MaxDocumentBytes)
	}
	return nil
}

// ExpectsType declares the types an upstream serves a channel's files with: CEP-16 and CEP-26 name none, and a web server's guess for
// `.zst`, `.msgpack.zst`, `.conda` and `.tar.bz2` varies. No HTML page is any of them.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	t := strings.ToLower(mediaType)
	if t == "application/octet-stream" || t == "binary/octet-stream" {
		return true
	}
	if p.Path == FileTerms {
		return t == "application/json" || t == "text/plain"
	}
	cp, ok := parsePath(p.Path)
	switch {
	case !ok:
		return false
	case cp.kind == kindRepodata:
		return t == "application/json" || t == "text/plain" || t == "text/json"
	case cp.kind == kindFile:
		return t == "application/x-bzip2" || t == "application/x-tar" || t == "application/zip" || t == "application/x-conda"
	}
	return t == "application/zstd" || t == "application/x-zstd" || t == "application/msgpack" || t == "application/x-msgpack"
}

// PrepareFill reads a fetched document before anything is stored (R-CONDA-012, R-CONDA-013): a shard index conda does not read, a
// classic index that names a place of its own for its files (H-4103) or is out of form, and a terms.json that is no JSON object are 502,
// and the stored copy stays.
func (remoteAdapter) PrepareFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	if p.Path == FileTerms {
		return formats.Prepared{}, checkTerms(body, size)
	}
	cp, ok := parsePath(p.Path)
	switch {
	case !ok:
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "conda: a remote stores a channel's documents only")
	case cp.kind == kindShardIndex:
		_, err := readStoredIndex(io.NewSectionReader(body, 0, size), size)
		return formats.Prepared{}, err
	case cp.kind == kindRepodata || cp.kind == kindRepodataZst:
		return formats.Prepared{}, checkClassic(ctx, io.NewSectionReader(body, 0, size), cp.kind == kindRepodataZst)
	}
	return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "conda: a remote stores a channel's documents only")
}

// shardLimits are the bounds a remote reads a shard index or a shard with.
func shardLimits() untrusted.Limits {
	l := untrusted.DefaultLimits()
	l.DocumentBytes = maxShardBytes
	return l
}

// invalidUpstream is the 502 of an upstream's document or shard the remote does not read.
func invalidUpstream(what string, err error) error {
	detail := "The upstream's " + what + " is not one conda reads"
	if e, ok := errs.As(err); ok && e.Detail != "" {
		detail += ": " + strings.TrimSuffix(e.Detail, ".")
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, detail+".", errs.WithCause(err))
}

// readStoredIndex reads a shard index as the upstream sent it, within shardLimits: 502 for one conda does not read.
func readStoredIndex(r io.Reader, size int64) (repodata.ShardIndex, error) {
	if size > MaxDocumentBytes {
		return repodata.ShardIndex{}, tooLarge("shard index", MaxDocumentBytes)
	}
	b, err := io.ReadAll(io.LimitReader(r, size))
	if err != nil {
		return repodata.ShardIndex{}, err
	}
	ix, err := repodata.ReadShardIndex(b, shardLimits())
	if err != nil {
		return repodata.ShardIndex{}, invalidUpstream("shard index", err)
	}
	return ix, nil
}

// checkClassic reads a classic index to its end, keeping nothing of it, and refuses one that names a place of its own for its files,
// wherever it does so (Q-CONDA-79): the stored bytes are what a client is sent, and it would fetch its files from there and not from
// Quader. A document cut short, or one that names info or a section twice, is refused as well: two clients take different ones [V-run].
func checkClassic(ctx context.Context, r io.Reader, zst bool) error {
	rd, closeFn, err := classicReader(r, zst)
	if err != nil {
		return invalidUpstream("classic index", err)
	}
	defer closeFn()
	return checked(ctx, "classic index", repodata.NewReader(untrusted.WithContext(ctx, rd), untrusted.DefaultLimits()).CheckAddresses())
}

// checked is the answer to a check for addresses of an upstream's index or shard: 502 for one that names an address (H-4103) and for one
// conda does not read.
func checked(ctx context.Context, what string, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if a, ok := errors.AsType[*repodata.AddressError](err); ok {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's "+what+" names a place of its own for its files, "+a.Error()+
			": a client would fetch them from there and not from Quader. A Conda remote serves no such channel (formats/conda.md H-4103).", errs.WithCause(err))
	}
	return invalidUpstream(what, err)
}

// classicReader is the decompressed stream of a stored classic index: a .zst within R-ARCH-028's StreamBytes and window.
func classicReader(r io.Reader, zst bool) (io.Reader, func(), error) {
	if !zst {
		return r, func() {}, nil
	}
	zr, err := untrusted.NewZstdReaderMax(r, untrusted.DefaultLimits().StreamBytes)
	if err != nil {
		return nil, nil, err
	}
	// The decoder runs on the reader's goroutine (concurrency 1): a stream left unread holds nothing that needs a close.
	return zr, func() {}, nil
}

// checkTerms holds terms.json to a JSON object within its bound.
func checkTerms(body io.ReaderAt, size int64) error {
	if size > maxTermsBytes {
		return tooLarge(FileTerms, maxTermsBytes)
	}
	b := make([]byte, size)
	if _, err := body.ReadAt(b, 0); err != nil && err != io.EOF {
		return err
	}
	var doc map[string]any
	if err := untrusted.UnmarshalJSON(b, untrusted.DefaultLimits(), &doc); err != nil {
		return invalidUpstream(FileTerms, err)
	}
	return nil
}

// OnFill records nothing: a remote's indexes are served as they are stored, and no row is parsed from them.
func (remoteAdapter) OnFill(context.Context, formats.Tx, formats.FillEvent) (formats.FillDecision, error) {
	return formats.FillByFetchTime, nil
}

// Rewrite renders a stored document for one response: a shard index with base_url and shards_base_url set to "", so that a client asks
// Quader for every shard and file (Q-CONDA-8), and without channel_relations, so that it tells no client to read another repository as well
// (Q-CONDA-83), every other member as the upstream wrote it; an index with neither, and every other document, unchanged. A classic index is
// served as a stream (serveClassic).
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, p formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	if cp, ok := parsePath(p.Path); !ok || cp.kind != kindShardIndex {
		return doc, nil
	}
	return rewriteIndex(doc)
}

// rewriteIndex sets the bases of a compressed shard index to "" and leaves its channel_relations out; the stored bytes for one with neither.
func rewriteIndex(doc []byte) ([]byte, error) {
	l := shardLimits()
	zr, err := untrusted.NewZstdReaderMax(bytes.NewReader(doc), l.Bound())
	if err != nil {
		return nil, invalidUpstream("shard index", err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		return nil, invalidUpstream("shard index", err)
	}
	out, info, err := repodata.RewriteIndexBases(plain, l)
	if err != nil {
		return nil, invalidUpstream("shard index", err)
	}
	if info.BaseURL == "" && info.ShardsBaseURL == "" && !info.Relations {
		return doc, nil
	}
	return repodata.Compress(out)
}

// AddressedByDigest implements [formats.DigestAddressed]: a shard's name is the SHA-256 of its bytes (CEP-16), whatever the remote's
// checksum policy says.
func (remoteAdapter) AddressedByDigest(p formats.Path) bool {
	cp, ok := parsePath(p.Path)
	return ok && cp.kind == kindShard
}

// BeforeArtifact is the road every shard and package file of a remote takes (R-CONDA-012, R-CONDA-014): a stored one is served as it is,
// with the digest of its item and no request to the upstream, a shard also after the upstream's index stopped naming it. A shard the
// stored index does not name is 404; one it names is held to its hash. A package file is held to the sha256 of its record; a file no
// record names announces none and is stored unverified (Q-CONDA-10). What the gate read is handed to the fetch (pendingFetches). The
// engine decides the delivery rules before it asks the gate (R-CUR-003). The cache view never contacts the upstream and announces nothing.
func (a remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	cp, ok := parsePath(p.Path)
	if !ok || (cp.kind != kindShard && cp.kind != kindFile) || rq.CacheView {
		return formats.Digests{}, nil
	}
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil {
		return formats.Digests{}, err
	} else if found {
		return formats.Digests{SHA256: it.Digests.SHA256}, nil
	}
	// The stored indexes are read through the host the engine hands the gate.
	hrq := *rq
	hrq.Host = h
	f, err := a.f.fetchFor(ctx, &hrq, cp)
	if err != nil {
		return formats.Digests{}, err
	}
	a.f.pending.put(rq.Repo.ID, p.Path, f)
	switch {
	case cp.kind == kindShard:
		return formats.Digests{SHA256: append([]byte(nil), cp.hash[:]...)}, nil
	case f.record.listed:
		return formats.Digests{SHA256: append([]byte(nil), f.record.sha256[:]...)}, nil
	}
	return formats.Digests{}, nil
}

// ProbeContent implements [formats.RemoteAdapter]: a probe's files are all of its content; a package file names nothing else.
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// pathBase is the last segment of a path.
func pathBase(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

// remoteIndex is a subdir's stored shard index as the remote reads it: the hash of each name's shard and the bases.
type remoteIndex struct {
	shards           map[string][32]byte
	base, shardsBase string
}

// owners are the names the index gives a shard's hash, sorted.
func (ix *remoteIndex) owners(sum [32]byte) []string {
	var out []string
	for name, h := range ix.shards {
		if h == sum {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// indexCache keeps the stored shard indexes a replica read last, parsed, by repository, subdir and the stored document's digest: a
// client's install reads one index and then many shards and files, each of which needs the index (Q-CONDA-40). It holds at most
// indexCacheNames names over all its indexes, at least the last one read; a changed document is a new key, so nothing is ever stale.
type indexCache struct {
	mu      sync.Mutex
	entries []indexEntry // the most recently used last
	names   int
}

// indexCacheNames bounds the names the cache holds: conda-forge's noarch and linux-64 and bioconda's two [V-live] hold about 50,000.
const indexCacheNames = 200_000

type indexEntry struct {
	key indexKey
	ix  *remoteIndex
}

type indexKey struct {
	repo   int64
	subdir string
	digest [32]byte
}

func (c *indexCache) get(k indexKey) *remoteIndex {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, e := range c.entries {
		if e.key == k {
			c.entries = append(append(c.entries[:i:i], c.entries[i+1:]...), e)
			return e.ix
		}
	}
	return nil
}

func (c *indexCache) put(k indexKey, ix *remoteIndex) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, e := range c.entries {
		if e.key.repo == k.repo && e.key.subdir == k.subdir {
			c.names -= len(e.ix.shards)
			c.entries = append(c.entries[:i:i], c.entries[i+1:]...)
			break
		}
	}
	c.entries = append(c.entries, indexEntry{key: k, ix: ix})
	c.names += len(ix.shards)
	for len(c.entries) > 1 && c.names > indexCacheNames {
		c.names -= len(c.entries[0].ix.shards)
		c.entries = c.entries[1:]
	}
}

// storedIndex reads a subdir's shard index through the engine (fresh, revalidated or fetched); found is false when the upstream has
// none.
func (f *Format) storedIndex(ctx context.Context, rq *formats.Request, subdir string) (*remoteIndex, bool, error) {
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: subdir + "/" + FileShardIndex}, "")
	if err != nil {
		return nil, false, err
	}
	if doc.Status.Negative || doc.Bytes == nil {
		return nil, false, nil
	}
	key := indexKey{repo: rq.RepoRef().ID, subdir: subdir, digest: doc.Digest}
	if ix := f.indexes.get(key); ix != nil {
		return ix, true, nil
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return nil, false, err
	}
	read, err := readStoredIndex(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, false, err
	}
	ix := &remoteIndex{shards: read.Shards, base: read.Info.BaseURL, shardsBase: read.Info.ShardsBaseURL}
	f.indexes.put(key, ix)
	return ix, true, nil
}

// fetchFor reads what the stored indexes say of a shard or a package file that is not stored (R-CONDA-012, R-CONDA-014): a shard's
// owners, 404 for a hash the index does not name or a subdir without one; a file's record from its name's shard, or without a shard index
// from the classic index, and the bases to fetch from.
func (f *Format) fetchFor(ctx context.Context, rq *formats.Request, cp condaPath) (fetch, error) {
	var out fetch
	ix, found, err := f.storedIndex(ctx, rq, cp.subdir)
	switch {
	case err != nil:
		return fetch{}, err
	case found:
		out.base, out.shardsBase = ix.base, ix.shardsBase
	case cp.kind == kindShard:
		return fetch{}, notFound("shard " + cp.path() + ": the upstream has no shard index of " + cp.subdir)
	}
	if cp.kind == kindShard {
		if out.owners = ix.owners(cp.hash); len(out.owners) == 0 {
			return fetch{}, notFound("shard " + cp.path() + ": the upstream's shard index does not name it")
		}
		return out, nil
	}
	if found {
		out.record, err = f.shardRecord(ctx, rq, ix, cp)
	} else {
		out.record, err = classicRecord(ctx, rq, cp)
	}
	return out, err
}

// shardRecord is a file's record in its name's shard; a name the index does not list, a shard without the file and a record without a
// sha256 leave the file unlisted.
func (f *Format) shardRecord(ctx context.Context, rq *formats.Request, ix *remoteIndex, cp condaPath) (fileRecord, error) {
	sum, ok := ix.shards[cp.file.Name]
	if !ok {
		return fileRecord{}, nil
	}
	body, err := f.shardBytes(ctx, rq, cp.subdir, sum, cp.file.Name)
	if err != nil {
		return fileRecord{}, err
	}
	s, err := repodata.ReadShard(body, shardLimits())
	if err != nil {
		return fileRecord{}, invalidUpstream("shard of "+cp.file.Name, err)
	}
	file := cp.file.String()
	for _, sec := range [][]repodata.ShardRecord{s.Packages, s.Conda} {
		for _, r := range sec {
			if r.File != file {
				continue
			}
			facts, err := r.Facts()
			if err != nil {
				return fileRecord{}, invalidUpstream("shard of "+cp.file.Name, err)
			}
			return fileRecord{listed: facts.HasSHA256, sha256: facts.SHA256, size: facts.Size}, nil
		}
	}
	return fileRecord{}, nil
}

// shardBytes reads a name's shard: the stored item, or the item the engine fetches for it now, held to its hash and its name (Q-CONDA-42).
func (f *Format) shardBytes(ctx context.Context, rq *formats.Request, subdir string, sum [32]byte, name string) ([]byte, error) {
	p := formats.Path{Path: shardPath(subdir, sum)}
	it, found, err := rq.Host.Remote().Cached(ctx, rq, p)
	if err != nil {
		return nil, err
	}
	if found {
		rc, err := rq.Host.Items().Open(ctx, it)
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return readBounded(rc, maxShardBytes, "shard")
	}
	// The fetch's answer is read here: a GET of the shard alone, whatever the client's request was.
	hr := rq.Clone(ctx)
	hr.Method = http.MethodGet
	for _, h := range []string{"Range", "If-Range", "If-None-Match", "If-Match", "If-Modified-Since", "If-Unmodified-Since"} {
		hr.Header.Del(h)
	}
	srq := *rq
	srq.Request = hr
	var c capture
	if err := rq.Host.Remote().Artifact(ctx, &srq, p, formats.Digests{}, &c); err != nil {
		return nil, err
	}
	if c.status != http.StatusOK {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The shard of "+name+" could not be read ("+strconv.Itoa(c.status)+").")
	}
	if c.over {
		return nil, tooLarge("shard of "+name, maxShardBytes)
	}
	return c.body, nil
}

// readBounded reads r whole, at most max bytes.
func readBounded(r io.Reader, max int64, what string) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, tooLarge(what, max)
	}
	return b, nil
}

// capture is the answer of a fetch the format reads itself: its status and at most maxShardBytes of its body.
type capture struct {
	header http.Header
	status int
	body   []byte
	over   bool
}

func (c *capture) Header() http.Header {
	if c.header == nil {
		c.header = http.Header{}
	}
	return c.header
}

func (c *capture) WriteHeader(code int) {
	if c.status == 0 {
		c.status = code
	}
}

func (c *capture) Write(b []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	if int64(len(c.body)+len(b)) > maxShardBytes {
		c.over = true
		return len(b), nil
	}
	c.body = append(c.body, b...)
	return len(b), nil
}

// classicRecord is a file's record in the stored classic index of its subdir, read by a streaming scan (R-CONDA-014): the .zst, else the
// plain document; a subdir without either, or a file it does not list, leaves the file unlisted.
func classicRecord(ctx context.Context, rq *formats.Request, cp condaPath) (fileRecord, error) {
	rc, err := openClassic(ctx, rq, cp.subdir)
	if err != nil || rc == nil {
		return fileRecord{}, err
	}
	defer rc.Close()
	r := repodata.NewReader(rc, untrusted.DefaultLimits())
	file := cp.file.String()
	for {
		if err := ctx.Err(); err != nil {
			return fileRecord{}, err
		}
		e, err := r.Next()
		if errors.Is(err, io.EOF) {
			return fileRecord{}, nil
		}
		if err != nil {
			return fileRecord{}, invalidUpstream("classic index", err)
		}
		if e.File == file && e.Type == cp.file.Type {
			return classicFacts(e.Record), nil
		}
	}
}

// classicFacts reads a classic record's sha256 and size from the members a client reads (their exact names); a record without a sha256 of
// 64 hex digits leaves the file unlisted.
func classicFacts(record []byte) fileRecord {
	members, err := untrusted.JSONObject(record, untrusted.DefaultLimits())
	if err != nil {
		return fileRecord{}
	}
	var m struct {
		SHA256 string
		Size   *int64
	}
	for name, to := range map[string]any{"sha256": &m.SHA256, "size": &m.Size} {
		if raw, ok := members[name]; ok && json.Unmarshal(raw, to) != nil {
			return fileRecord{}
		}
	}
	out := fileRecord{size: -1}
	if m.Size != nil {
		out.size = *m.Size
	}
	if len(m.SHA256) == 2*sha256.Size {
		if _, err := hex.Decode(out.sha256[:], []byte(m.SHA256)); err == nil {
			out.listed = true
		}
	}
	return out
}

// openClassic opens the stored classic index of a subdir, decompressed: the .zst where the upstream has one, else the plain document;
// nil when it has neither. The documents are read through the engine (fresh, revalidated or fetched).
func openClassic(ctx context.Context, rq *formats.Request, subdir string) (io.ReadCloser, error) {
	doc, zst, err := classicDoc(ctx, rq, subdir, false)
	if err != nil || doc == nil {
		return nil, err
	}
	return openDoc(ctx, doc, zst)
}

// classicDoc reads the stored classic index of a subdir through the engine (R-CONDA-013): repodata.json.zst first; after its 404, unless
// zstOnly, repodata.json. doc is the negative document of the last asked when the upstream has neither, nil only on an error.
func classicDoc(ctx context.Context, rq *formats.Request, subdir string, zstOnly bool) (doc *formats.RemoteDocument, zst bool, err error) {
	doc, err = rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: subdir + "/" + FileRepodataZst}, "")
	if err != nil {
		return nil, false, err
	}
	if !doc.Status.Negative || zstOnly {
		return doc, !doc.Status.Negative, nil
	}
	doc, err = rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: subdir + "/" + FileRepodata}, "")
	if err != nil {
		return nil, false, err
	}
	return doc, false, nil
}

// openDoc opens a stored classic index decompressed; nil for a negative document.
func openDoc(ctx context.Context, doc *formats.RemoteDocument, zst bool) (io.ReadCloser, error) {
	if doc.Status.Negative || doc.Open == nil {
		return nil, nil
	}
	rc, err := doc.Open(ctx)
	if err != nil {
		return nil, err
	}
	r, done, err := classicReader(rc, zst)
	if err != nil {
		_ = rc.Close()
		return nil, invalidUpstream("classic index", err)
	}
	return readCloser{Reader: r, close: func() error { done(); return rc.Close() }}, nil
}

type readCloser struct {
	io.Reader
	close func() error
}

func (r readCloser) Close() error { return r.close() }
