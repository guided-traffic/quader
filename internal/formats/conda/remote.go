package conda

import (
	"bytes"
	"context"
	"encoding/hex"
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
	"github.com/guided-traffic/quader/internal/workmem"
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
	// A shard and a package file are answered from the remote engine's answer and never read back from the store, so the remote can pass
	// them through (R-REPO-044, Q-REPO-595).
	d.PassThrough = true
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

// tooLarge is the 502 of a document or a shard of size bytes, above its bound: nothing is stored, the stored copy stays.
func tooLarge(what string, max, size int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"The upstream's "+what+" is larger than "+strconv.FormatInt(max>>20, 10)+" MiB, the most a Conda remote reads.",
		errs.WithBound(errs.BoundUpstreamDocumentBytes, max, size))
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
		return tooLarge(FileTerms, maxTermsBytes, resp.ContentLength)
	case !ok, cp.kind == kindFile:
		return nil
	case cp.kind == kindShard && resp.ContentLength > maxShardBytes:
		return tooLarge("shard", maxShardBytes, resp.ContentLength)
	case resp.ContentLength > MaxDocumentBytes:
		return tooLarge(pathBase(p.Path), MaxDocumentBytes, resp.ContentLength)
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
		work := workmem.NewMeter(ctx, classicChargeStep)
		defer work.Release()
		_, err := readStoredIndex(ctx, work, io.NewSectionReader(body, 0, size), size)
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

// invalidUpstream is the 502 of an upstream's document or shard the remote does not read. The memory guard's refusal says nothing of it and
// stays as it is.
func invalidUpstream(what string, err error) error {
	if untrusted.NoRoom(err) {
		return err
	}
	detail := "The upstream's " + what + " is not one conda reads"
	if e, ok := errs.As(err); ok && e.Detail != "" {
		detail += ": " + strings.TrimSuffix(e.Detail, ".")
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, detail+".", errs.WithCause(err))
}

// unreadIndex is the error of a read of a stored index or shard: a refusal or a bound says that conda does not read it, which is the
// upstream's (invalidUpstream); any other is as it came, the store's or the end of the request.
func unreadIndex(what string, err error) error {
	if untrusted.IsRefused(err) || untrusted.IsTooLarge(err) {
		return invalidUpstream(what, err)
	}
	return err
}

// readStoredIndex is readIndex of the size bytes of r, which are charged as well.
func readStoredIndex(ctx context.Context, work *workmem.Meter, r io.Reader, size int64) (repodata.ShardIndex, error) {
	if size > MaxDocumentBytes {
		return repodata.ShardIndex{}, tooLarge("shard index", MaxDocumentBytes, size)
	}
	b, err := work.ReadAll(io.LimitReader(r, size), size)
	if err != nil {
		return repodata.ShardIndex{}, err
	}
	return readIndex(ctx, work, b)
}

// checkClassic reads a classic index to its end, keeping nothing of it, and refuses one that names a place of its own for its files,
// wherever it does so (Q-CONDA-79): the stored bytes are what a client is sent, and it would fetch its files from there and not from
// Quader. A document cut short, or one that names info or a section twice, is refused as well: two clients take different ones [V-run].
func checkClassic(ctx context.Context, r io.Reader, zst bool) error {
	rd, closeFn, err := classicReader(ctx, r, zst)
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
			": a client would fetch them from there and not from Quader. A Conda remote serves no such channel (formats/conda.md H-4103).", errs.WithCause(err), errs.WithOwnRule())
	}
	return invalidUpstream(what, err)
}

// classicReader is the decompressed stream of a stored classic index: a .zst within R-ARCH-028's StreamBytes and window. A stream that is
// not valid Zstandard is refused; an error of r passes through as it is. done gives back what the decoder is charged, also where the
// stream is left before its end.
func classicReader(ctx context.Context, r io.Reader, zst bool) (_ io.Reader, done func(), _ error) {
	if !zst {
		return r, func() {}, nil
	}
	src := &storedBytes{r: r}
	zr, err := untrusted.NewZstdReaderMax(ctx, src, untrusted.DefaultLimits().StreamBytes)
	if err != nil {
		return nil, nil, err
	}
	return &inflated{zr: zr, src: src}, func() { untrusted.CloseDecoder(zr) }, nil
}

// inflated reads a .zst through zr and tells what ended it: src, or a stream that is not valid.
type inflated struct {
	zr  io.Reader
	src *storedBytes
}

func (i *inflated) Read(p []byte) (int, error) {
	n, err := i.zr.Read(p)
	switch {
	case err == nil || errors.Is(err, io.EOF):
	case i.src.err != nil:
		err = i.src.err
	case !untrusted.IsRefused(err) && !untrusted.IsTooLarge(err) && !untrusted.NoRoom(err):
		err = untrusted.Refused("the content is not a valid Zstandard stream", errs.WithCause(err))
	}
	return n, err
}

// checkTerms holds terms.json to a JSON object within its bound.
func checkTerms(body io.ReaderAt, size int64) error {
	if size > maxTermsBytes {
		return tooLarge(FileTerms, maxTermsBytes, size)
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
func (remoteAdapter) Rewrite(ctx context.Context, _ formats.RemoteContext, p formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	if cp, ok := parsePath(p.Path); !ok || cp.kind != kindShardIndex {
		return doc, nil
	}
	work := workmem.NewMeter(ctx, classicChargeStep)
	defer work.Release()
	return rewriteIndex(ctx, work, doc)
}

// rewriteIndex sets the bases of a compressed shard index to "" and leaves its channel_relations out; the stored bytes for one with neither.
// What it holds is charged to work first (index.go).
func rewriteIndex(ctx context.Context, work *workmem.Meter, doc []byte) ([]byte, error) {
	l := shardLimits()
	n, err := plainBytes(ctx, doc)
	if err != nil {
		return nil, err
	}
	if err := work.Add(2 * n); err != nil {
		return nil, err
	}
	zr, err := untrusted.NewZstdReaderMax(ctx, bytes.NewReader(doc), l.Bound())
	if err != nil {
		return nil, invalidUpstream("shard index", err)
	}
	defer untrusted.CloseDecoder(zr)
	plain := make([]byte, n)
	if _, err := io.ReadFull(zr, plain); err != nil {
		return nil, invalidUpstream("shard index", err)
	}
	out, info, err := repodata.RewriteIndexBases(plain, l)
	if err != nil {
		return nil, invalidUpstream("shard index", err)
	}
	if info.BaseURL == "" && info.ShardsBaseURL == "" && !info.Relations {
		return doc, nil
	}
	if err := work.Add(repodata.CompressorBytes(n)); err != nil {
		return nil, err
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

// indexNeed is what a reader of a shard index the upstream refuses needs of the subdir's classic index to go on without the shards.
type indexNeed uint8

const (
	// needCurrent: the index is stored and within its period, or was fetched now. Who is told that the subdir has no shard index needs it: it
	// proves that the upstream refused the path and not the credential.
	needCurrent indexNeed = iota
	// needFound: any classic index, a stale one included, as a package file's record is read from it.
	needFound
)

// shardIndexDoc reads a subdir's shard index through the engine (fresh, revalidated or fetched); a negative document when the upstream
// has none, or refuses it and serves the classic index as need says (Q-CONDA-69390). Every reader of the index takes it from here.
func (f *Format) shardIndexDoc(ctx context.Context, rq *formats.Request, subdir string, need indexNeed) (*formats.RemoteDocument, error) {
	return f.refused.Document(ctx, rq, subdir+"/"+FileShardIndex, func(ctx context.Context) (bool, error) {
		doc, _, err := f.classicDoc(ctx, rq, subdir, false)
		if need == needFound {
			return doc.Found(), err
		}
		return err == nil && doc.Current(), nil
	})
}

// storedIndex is a subdir's stored shard index; found is false when the subdir is read without one (shardIndexDoc).
func (f *Format) storedIndex(ctx context.Context, rq *formats.Request, subdir string) (*remoteIndex, bool, error) {
	return f.indexFor(ctx, rq, subdir, needCurrent)
}

// indexFor is storedIndex for a reader with the need given.
func (f *Format) indexFor(ctx context.Context, rq *formats.Request, subdir string, need indexNeed) (*remoteIndex, bool, error) {
	doc, err := f.shardIndexDoc(ctx, rq, subdir, need)
	if err != nil {
		return nil, false, err
	}
	if doc.Status.Negative || doc.Bytes == nil {
		return nil, false, nil
	}
	ix, err := keptIndex(ctx, rq.Host.Readings(), subdir, doc.Digest, doc.Size, doc.Bytes)
	return ix, err == nil, err
}

// keptIndex is the replica's reading of a subdir's stored shard index of the digest, read from its bytes where none is kept.
func keptIndex(ctx context.Context, c formats.ReadingCache, subdir string, digest [32]byte, size int64, body func(context.Context) ([]byte, error)) (*remoteIndex, error) {
	return formats.LoadReading(ctx, c, readingKey(readingShardIndex, subdir, digest), func(ctx context.Context) (*remoteIndex, int64, error) {
		work := workmem.NewMeter(ctx, classicChargeStep)
		defer work.Release()
		if err := work.Add(size); err != nil {
			return nil, 0, err
		}
		b, err := body(ctx)
		if err != nil {
			return nil, 0, err
		}
		read, err := readIndex(ctx, work, b)
		if err != nil {
			return nil, 0, err
		}
		ix := &remoteIndex{shards: read.Shards, base: read.Info.BaseURL, shardsBase: read.Info.ShardsBaseURL}
		return ix, ix.bytes(), nil
	})
}

// fetchFor reads what the stored indexes say of a shard or a package file that is not stored (R-CONDA-012, R-CONDA-014): a shard's
// owners, 404 for a hash the index does not name or a subdir without one; a file's record from its name's shard, or without a shard index
// from the classic index, and the bases to fetch from.
func (f *Format) fetchFor(ctx context.Context, rq *formats.Request, cp condaPath) (fetch, error) {
	var out fetch
	need := needFound
	if cp.kind == kindShard {
		need = needCurrent // without a shard index the shard is the client's 404
	}
	ix, found, err := f.indexFor(ctx, rq, cp.subdir, need)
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
		out.record, err = f.classicRecord(ctx, rq, cp)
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
	s, err := repodata.ReadShard(ctx, body, shardLimits())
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
// A stored shard whose object is lost is fetched as one that is not stored (Q-REPO-202).
func (f *Format) shardBytes(ctx context.Context, rq *formats.Request, subdir string, sum [32]byte, name string) ([]byte, error) {
	p := formats.Path{Path: shardPath(subdir, sum)}
	body, found, err := heldShard(ctx, rq, p)
	if found || err != nil && !errs.ContentLost(err) {
		return body, err
	}
	body, err = rq.Host.Remote().FetchOwn(ctx, rq, p, formats.Digests{}, maxShardBytes)
	switch {
	case errors.Is(err, formats.ErrOwnFetchTooLong):
		return nil, tooLarge("shard of "+name, maxShardBytes, maxShardBytes+1)
	case errors.Is(err, formats.ErrOwnFetchCut):
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The shard of "+name+" could not be read.", errs.WithCause(err))
	}
	return body, err
}

// heldShard reads the shard the remote stores at p; found is false where it stores none or its object cannot be opened.
func heldShard(ctx context.Context, rq *formats.Request, p formats.Path) (body []byte, found bool, err error) {
	it, found, err := rq.Host.Remote().Cached(ctx, rq, p)
	if err != nil || !found {
		return nil, false, err
	}
	rc, err := rq.Host.Items().Open(ctx, it)
	if err != nil {
		return nil, false, err
	}
	defer rc.Close()
	body, err = readBounded(rc, maxShardBytes, "shard")
	return body, true, err
}

// readBounded reads r whole, at most max bytes.
func readBounded(r io.Reader, max int64, what string) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, tooLarge(what, max, int64(len(b)))
	}
	return b, nil
}

// classicDoc reads the stored classic index of a subdir through the engine (R-CONDA-013): repodata.json.zst first; after its 404 or its
// refusal, unless zstOnly, repodata.json. doc is the negative document of the last asked when the upstream has neither, nil only on an
// error. With zstOnly a refused .zst is absent only while another index of the subdir is current (Q-CONDA-69390).
func (f *Format) classicDoc(ctx context.Context, rq *formats.Request, subdir string, zstOnly bool) (doc *formats.RemoteDocument, zst bool, err error) {
	read := func(ctx context.Context, name string) (*formats.RemoteDocument, error) {
		return rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: subdir + "/" + name}, "")
	}
	var plain *formats.RemoteDocument
	doc, err = f.refused.Document(ctx, rq, subdir+"/"+FileRepodataZst, func(ctx context.Context) (bool, error) {
		if zstOnly {
			return f.otherCurrent(ctx, rq, subdir, read), nil
		}
		var err error
		plain, err = read(ctx, FileRepodata)
		return plain.Found(), err
	})
	switch {
	case err != nil:
		return nil, false, err
	case !doc.Status.Negative || zstOnly:
		return doc, !doc.Status.Negative, nil
	case plain != nil:
		return plain, false, nil
	}
	if plain, err = read(ctx, FileRepodata); err != nil {
		return nil, false, err
	}
	return plain, false, nil
}

// otherCurrent reports whether an index of the subdir beside repodata.json.zst is current: repodata.json, else the shard index. They are
// read with the engine's call alone, since the shard index's own reading asks classicDoc.
func (f *Format) otherCurrent(ctx context.Context, rq *formats.Request, subdir string, read func(context.Context, string) (*formats.RemoteDocument, error)) bool {
	if doc, err := read(ctx, FileRepodata); err == nil && doc.Current() {
		return true
	}
	if f.refused.Refused(rq, subdir+"/"+FileShardIndex) {
		return false
	}
	doc, err := read(ctx, FileShardIndex)
	return err == nil && doc.Current()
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
	r, done, err := classicReader(ctx, rc, zst)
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
