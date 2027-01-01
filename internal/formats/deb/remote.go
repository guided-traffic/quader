package deb

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The remote class (R-DEB-019 to R-DEB-023). The remote engine owns the request path, the freshness, the collapsing of concurrent
// fetches, the negative cache and the circuit (R-REPO-025 to R-REPO-031); this file is what the format adds to it: where the
// archive's files are (below remote.url, at the path the client asks for), what a release document must be before it is stored
// (parsed, and verified against deb.upstreamKeys when the remote has them), and what is recorded of it in the transaction that stores
// it. The gate of the pool files is remote_gate.go, the shadowing check remote_names.go, the answers a client sees handlers_remote.go.
// The upstream's files are passed through byte for byte: quader signs nothing of a remote (Q-DEB-13).

// remoteAdapter embeds the defaults of the contract: no pass-through queries.
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter = remoteAdapter{}
	_ formats.FactsGate     = remoteAdapter{}
	_ formats.NameServer    = remoteAdapter{}
	_ formats.Revalidator   = remoteAdapter{}
)

// remoteKind is how a path of a remote repository behaves (R-DEB-021, R-DEB-022).
type remoteKind int

const (
	// rkNone is a path outside the layout of an archive.
	rkNone remoteKind = iota
	// rkRelease is a release document of a directory: InRelease, Release or Release.gpg.
	rkRelease
	// rkIndex is a file a release names: any file below dists/ that is no by-hash file, no patch and no package file, and an index name
	// of a flat directory. A metadata document served while its SHA-256 is the one the stored release lists.
	rkIndex
	// rkByHash is a SHA-256 or SHA-512 by-hash file of a release directory below dists/ or of a flat directory: content addressed by
	// the digest in its path.
	rkByHash
	// rkNoHash is a by-hash file of MD5Sum or SHA1: no upstream request, 404.
	rkNoHash
	// rkPatch is a file below a *.diff directory that is no Index: a pdiff patch, passed through as content.
	rkPatch
	// rkContent is a package file, wherever the archive keeps it, or any other file outside dists/: content.
	rkContent
)

// remotePath is a canonical path of a remote repository taken apart.
type remotePath struct {
	kind remoteKind
	// dir and doc name the release directory and document of an rkRelease path.
	dir, doc string
	// algo and digest are the algorithm directory and the hex digest of an rkByHash path.
	algo, digest string
}

func analyzeRemote(p string) remotePath {
	segs := strings.Split(p, "/")
	n := len(segs)
	file := segs[n-1]
	if segs[0] == dirDists {
		if n < 3 {
			return remotePath{}
		}
		if n >= 4 && segs[n-3] == DirByHash {
			return byHashOf(segs[n-2], file)
		}
		if IsReleaseFile(file) {
			return remotePath{kind: rkRelease, dir: strings.Join(segs[:n-1], "/"), doc: file}
		}
		if strings.HasSuffix(segs[n-2], ".diff") && file != "Index" {
			return remotePath{kind: rkPatch}
		}
		if distsPackage(segs) {
			return remotePath{kind: rkContent}
		}
		return remotePath{kind: rkIndex}
	}
	if n >= 3 && segs[n-3] == DirByHash {
		// APT asks a flat directory by hash as it asks a suite when its release says Acquire-By-Hash, <dir>/by-hash/SHA512/<hex>
		// (formats/debian.md Q-DEB-162).
		return byHashOf(segs[n-2], file)
	}
	if IsReleaseFile(file) {
		return remotePath{kind: rkRelease, dir: strings.Join(segs[:n-1], "/"), doc: file}
	}
	if n >= 2 && strings.HasSuffix(segs[n-2], ".diff") {
		if file == "Index" {
			return remotePath{kind: rkIndex}
		}
		return remotePath{kind: rkPatch}
	}
	if IsIndexName(file) {
		return remotePath{kind: rkIndex}
	}
	return remotePath{kind: rkContent}
}

// byHashOf is the by-hash file of an algorithm directory and a file name: SHA-256 and SHA-512 are content addressed by their digest,
// MD5Sum and SHA1 are not served (rkNoHash), anything else is outside the layout.
func byHashOf(algo, file string) remotePath {
	switch {
	case algo == HashSHA256 && ValidSHA256Hex(file):
		return remotePath{kind: rkByHash, algo: algo, digest: file}
	case algo == HashSHA512 && len(file) == 128 && isHex(file):
		return remotePath{kind: rkByHash, algo: algo, digest: file}
	case algo == "MD5Sum" || algo == "SHA1":
		return remotePath{kind: rkNoHash}
	}
	return remotePath{}
}

func isHex(s string) bool {
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return s != ""
}

// suiteOf is the name of the suite a release directory below dists/ is; "" for a flat directory, which has no name to compare.
func suiteOf(dir string) string { return strings.TrimPrefix(dir, dirDists+"/") }

// SuiteOfDir names a release directory of a remote as a screen does: the suite below dists/, a flat directory by its path, "" for a flat
// repository at the address itself.
func SuiteOfDir(dir string) string { return suiteOf(dir) }

// joinDir is a path below a release directory.
func joinDir(dir, rel string) string {
	if dir == "" {
		return rel
	}
	return dir + "/" + rel
}

// UpstreamRequest maps a canonical path to the upstream request (R-DEB-019): the path below remote.url, the same path the client asked
// for, every segment percent-encoded again (R-REPO-025), so a client's "..;" reaches the upstream as the name "..%3B" and never as a dot
// segment with a path parameter. The address is derived from the repository's URL, never from a host a client named.
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if analyzeRemote(p.Path).kind == rkNone {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
	}
	u, err := upstreamurl.Path(rc.Upstream, p.Path)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return req, nil
}

// UpstreamQuery maps the read of a listed index outside the cache (exchangeIndex) to its upstream request, the request UpstreamRequest
// makes for the path (R-DEB-021). Nothing else of a Debian remote is passed through.
func (a remoteAdapter) UpstreamQuery(ctx context.Context, rc formats.RemoteContext, q formats.Query) (*http.Request, error) {
	if analyzeRemote(q.Path.Path).kind != rkIndex || len(q.Params) != 0 {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The Debian remote passes the read of a listed index through and nothing else.")
	}
	return a.UpstreamRequest(ctx, rc, q.Path, "")
}

// AcceptResponse bounds what is read before a byte is stored: a release document is at most 16 MiB (R-DEB-019, R-DEB-034).
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	if rp := analyzeRemote(p.Path); rp.kind == rkRelease {
		if resp.ContentLength > release.MaxBytes {
			return releaseTooLong(resp.ContentLength)
		}
		resp.Body = &boundedBody{rc: resp.Body, left: release.MaxBytes}
	}
	return nil
}

// boundedBody passes a body through up to a limit and fails with an upstream error beyond it, so a release of an upstream that sends no
// length is refused and not read to the metadata limit.
type boundedBody struct {
	rc   io.ReadCloser
	left int64
}

func (b *boundedBody) Read(p []byte) (int, error) {
	n, err := b.rc.Read(p)
	b.left -= int64(n)
	if b.left < 0 {
		return n, releaseTooLong(release.MaxBytes - b.left)
	}
	return n, err
}

func (b *boundedBody) Close() error { return b.rc.Close() }

// releaseTooLong is the refusal of a release document of n bytes, past release.MaxBytes: n is its Content-Length or, for an answer
// without one, the bytes read when the bound stopped it. The bound is Quader's, which a download names as Quader's and does not retry
// (remote-curation.md R-CUR-034).
func releaseTooLong(n int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeDebReleaseInvalid, "The upstream's release document is longer than 16 MiB.",
		errs.WithBound(errs.BoundReleaseDocumentBytes, release.MaxBytes, n))
}

// ExpectsType declares that the files of an archive are not web pages: whatever type an upstream gives them (text/plain for a Release,
// application/x-xz for an index, octet-stream or a CDN's own for a package) the engine does not block, however
// integrity.blockUnexpectedContentTypes is set (R-REPO-042). A page of HTML is no file of an archive.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	if analyzeRemote(p.Path).kind == rkNone {
		return false
	}
	mt := strings.ToLower(mediaType)
	return !strings.HasPrefix(mt, "text/html") && mt != "application/xhtml+xml"
}

// releaseFill is a release document that passed PrepareFill: what OnFill records.
type releaseFill struct {
	rel      *release.Release
	dir, doc string
	sum      [32]byte
	signer   string
	// checks are the settings the document was checked with, and body its bytes: OnFill checks it again when the keys its transaction
	// reads are others (Q-DEB-133).
	checks releaseChecks
	body   []byte
}

// releaseFileCost is what a file a release lists costs beside the document's text.
const releaseFileCost = 256

// upstreamProject is the key of the project of the repositories the product declares (wellknown.ProjectKey, which a format does not import).
const upstreamProject = "upstream"

// releaseChecks are the settings a remote judges a release document with.
type releaseChecks struct {
	keys rows.UpstreamKeys
	// acceptExpired is deb.acceptExpiredReleases.
	acceptExpired bool
	// fixed says that the product declares the repository's settings, so a refusal names none of them to switch (R-REPO-069).
	fixed bool
}

// checksOf are the checks of the settings of a repository of the project.
func checksOf(set Settings, project string) releaseChecks {
	return releaseChecks{keys: set.Keys(), acceptExpired: set.AcceptExpiredReleases, fixed: project == upstreamProject}
}

// suite judges a release that verified against the directory it was asked for: its name, and its Valid-Until (R-DEB-019).
func (c releaseChecks) suite(rel *release.Release, dir string, now time.Time) error {
	suite := release.SuiteOf(dir)
	if err := rel.CheckSuite(suite); err != nil {
		return releaseError(err, rows.UpstreamKeys{})
	}
	if e, ok := release.Expired(rel.CheckValidUntil(suite, now, c.acceptExpired)); ok {
		return expiredRelease(e, !c.fixed)
	}
	return nil
}

// expiredRelease is the 502 of a release whose Valid-Until has passed: the date and the reason stand beside the sentence, which names
// the setting for an archive where advise says the repository has it (R-DEB-019, Q-DEB-23060).
func expiredRelease(e *release.ExpiredError, advise bool) error {
	detail := "The upstream's release document is not accepted: " + e.Error() + "."
	if advise {
		detail = e.Advice()
	}
	return errs.E(errs.UpstreamFailed, errs.CodeDebReleaseInvalid, detail, errs.WithCause(e),
		errs.WithExtension("reason", release.ReasonValidUntilPassed), errs.WithExtension("validUntil", e.ValidUntil.UTC().Format(time.RFC3339)))
}

// invalidRelease is the 502 of a release document that is not what it must be (R-DEB-019).
func invalidRelease(detail string, cause error) error {
	return errs.E(errs.UpstreamFailed, errs.CodeDebReleaseInvalid, "The upstream's release document is not accepted: "+detail, errs.WithCause(cause))
}

// rolledBackRelease is the 502 of a release older than the directory's floor, where the remote holds no newer one to serve (R-DEB-019).
func rolledBackRelease() error {
	return invalidRelease("its Date is older than the newest release verified for this directory.", release.ErrRolledBack)
}

// upstreamMoved is the 503 of a release fetched from an address the repository has left since: it says nothing of the new address, so it is
// neither recorded nor stored, and the client asks again (R-DEB-019, Q-DEB-45090).
func upstreamMoved() error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable,
		"The address of the repository's upstream changed while its release was fetched from the one before; retry.", errs.WithRetryAfter(time.Second))
}

// upstreamURL is remote.url of the request's repository, "" where it is no remote.
func upstreamURL(rq *formats.Request) string {
	s, _ := rq.Repo.Remote()
	return s.URL
}

// PrepareFill checks a fetched release document before anything is stored, outside every transaction (R-ARCH-019, R-DEB-019): at most
// 16 MiB; an InRelease parses as one cleartext-signed message whose Hash header, when present, matches its signatures; the text
// parses as one paragraph with a Date and a checksum section whose lines parse. With deb.upstreamKeys a signature verifies (R-DEB-020),
// and Suite or Codename equals the requested suite and Valid-Until has not passed, unless deb.acceptExpiredReleases is on. A failure stores
// nothing and answers 502; the stored copy stays. A Release.gpg is checked together with its Release when it is served (handlers_remote.go).
func (remoteAdapter) PrepareFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	rp := analyzeRemote(p.Path)
	if rp.kind != rkRelease || rp.doc == FileReleaseGPG {
		return formats.Prepared{}, nil
	}
	if size > release.MaxBytes {
		return formats.Prepared{}, invalidRelease("it is longer than 16 MiB.", nil)
	}
	doc, err := io.ReadAll(io.NewSectionReader(body, 0, size))
	if err != nil {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "The fetched document cannot be read.", errs.WithCause(err))
	}
	project := ""
	if rc.Repo != nil {
		project = rc.Repo.Name.Project
	}
	rf, err := checkRelease(rp, doc, checksOf(SettingsOf(rc.Settings), project))
	if err != nil {
		return formats.Prepared{}, err
	}
	// The document's bytes and, of each file it lists, a row and a digest live on with the fill (Q-ARCH-1566).
	if err := workmem.Hold(ctx, size+releaseFileCost*int64(len(rf.rel.Files)+len(rf.rel.SHA512))); err != nil {
		return formats.Prepared{}, err
	}
	return formats.Prepared{Data: rf}, nil
}

// checkRelease reads a release document of a directory and, with keys, verifies it and checks its suite (R-DEB-019, R-DEB-020): the
// check of PrepareFill, and of OnFill again when the keys changed while the document was fetched (Q-DEB-133).
func checkRelease(rp remotePath, doc []byte, checks releaseChecks) (*releaseFill, error) {
	certs, err := certsOf(checks.keys)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var (
		rel    *release.Release
		signer string
	)
	if rp.doc == FileInRelease {
		rel, signer, err = release.Signed(doc, certs, now)
	} else {
		rel, err = release.Parse(doc)
	}
	if err != nil {
		return nil, releaseError(err, checks.keys)
	}
	if len(certs) > 0 {
		if err := checks.suite(rel, rp.dir, now); err != nil {
			return nil, err
		}
	}
	return &releaseFill{
		rel: rel, dir: rp.dir, doc: rp.doc, sum: sha256.Sum256(doc), signer: signer, checks: checks, body: doc,
	}, nil
}

// releaseError maps the failure of reading a release to the answer of R-DEB-019: a signature that does not verify against the keys of
// the remote is deb_upstream_signature_invalid, anything else, and every failure without keys, deb_release_invalid.
func releaseError(err error, keys rows.UpstreamKeys) error {
	var ve *openpgp.VerifyError
	if errors.As(err, &ve) && keys.Set() && (ve.Reason == openpgp.ReasonWeakKey || ve.Reason == openpgp.ReasonLargeKey) {
		return errs.E(errs.UpstreamFailed, errs.CodeDebUpstreamSignatureInvalid,
			"No key of deb.upstreamKeys verifies the upstream's release document: "+ve.Detail+".", errs.WithCause(err))
	}
	if errors.As(err, &ve) && keys.Set() {
		when := "valid then and now"
		if keys.AcceptExpired {
			when = "valid when it signed"
		}
		return errs.E(errs.UpstreamFailed, errs.CodeDebUpstreamSignatureInvalid,
			"The upstream's release document is not signed by a key of deb.upstreamKeys that was "+when+" ("+ve.Reason+").",
			errs.WithCause(err))
	}
	var re *release.Error
	if errors.As(err, &re) {
		return invalidRelease(re.Reason+".", nil)
	}
	return invalidRelease(err.Error()+".", err)
}

// OnFill runs inside the transaction that upserts the document's cache entry, under the entry's row lock (R-ARCH-008). A release
// document is recorded with the anti-rollback decision (R-DEB-019, Q-DEB-35, Q-DEB-42): an older release than the floor leaves the
// stored document in place, and is refused where none is stored (Q-DEB-37510). A plain index is checked against the file the stored release lists, and a Packages index enqueues its
// parse in the same transaction (R-DEB-023). Everything else owns no row.
func (a remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	rp := analyzeRemote(ev.Path.Path)
	switch rp.kind {
	case rkRelease:
		rf, ok := ev.Prepared.Data.(*releaseFill)
		if !ok {
			return formats.FillByFetchTime, nil
		}
		st, err := storeOf(ev.Data)
		if err != nil {
			return formats.FillByFetchTime, err
		}
		// The fill the entry keeps (a later fetch is stored already) records nothing (R-REPO-026).
		if !ev.StoredAt.IsZero() && ev.StoredAt.After(ev.FetchedAt) {
			return formats.FillByFetchTime, nil
		}
		// The document was fetched from the address and checked against the keys its request began with; a change of either may have
		// committed since. This transaction reads both under a share lock of the repository's row: a release of an address the repository
		// has left is refused, so nothing of it is stored (Q-DEB-45090), and the keys are the ones it is recorded under (Q-DEB-133).
		now, err := st.UpstreamNow(ctx, tx, ev.Repo.ID)
		if err != nil {
			return formats.FillByFetchTime, err
		}
		if now.URL != ev.Upstream {
			return formats.FillByFetchTime, upstreamMoved()
		}
		if now.Keys != rf.checks.keys || now.AcceptExpiredReleases != rf.checks.acceptExpired {
			again := rf.checks
			again.keys, again.acceptExpired = now.Keys, now.AcceptExpiredReleases
			if rf, err = checkRelease(rp, rf.body, again); err != nil {
				return formats.FillByFetchTime, err
			}
		}
		if rf.rel.Date.After(ev.FetchedAt.Add(openpgp.ClockSkew)) {
			return formats.FillByFetchTime, invalidRelease("its Date lies more than 10 minutes after the time of the database.", nil)
		}
		dec, err := st.RecordRelease(ctx, tx, rf.rel.Record(ev.Repo.ID, rf.dir, rf.doc, rf.sum, rf.signer, now))
		if err != nil {
			return formats.FillByFetchTime, err
		}
		if dec.RolledBack {
			a.f.replicaOfPort(ev.Data).met.rollback(ev.Repo.Name.String())
			if ev.StoredAt.IsZero() {
				return formats.FillByFetchTime, rolledBackRelease() // no document to keep: the engine would store this one
			}
			return formats.FillKeepStored, nil
		}
		return formats.FillByFetchTime, nil
	case rkIndex:
		return indexFilled(ctx, tx, ev)
	}
	return formats.FillByFetchTime, nil
}

// indexFilled checks a fetched plain index against the stored release (R-DEB-021): it must be the file the release lists for the path,
// or the fill stores nothing and answers 502 deb_index_mismatch. A Packages index enqueues its parse (R-DEB-023), and so does the English
// translation, whose long descriptions the catalogue's search reads (Q-CUR-269).
func indexFilled(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	st, err := storeOf(ev.Data)
	if err != nil {
		return formats.FillByFetchTime, err
	}
	dir, rel, ok, err := releaseDirOf(ctx, st, ev.Repo.ID, ev.Path.Path)
	if err != nil || !ok {
		return formats.FillByFetchTime, err
	}
	listed, found, err := st.ListedFile(ctx, tx, ev.Repo.ID, dir, rel)
	if err != nil || !found {
		return formats.FillByFetchTime, err
	}
	if listed.SHA256 != ev.Digest {
		return formats.FillByFetchTime, errs.E(errs.UpstreamFailed, errs.CodeDebIndexMismatch,
			"The upstream served an index that is not the file its release lists; nothing is stored.")
	}
	if base, _, isIndex := rows.IndexBase(rel); isIndex && !rows.IsSources(base) {
		return formats.FillByFetchTime, st.EnqueueParse(ctx, tx, ev.Repo.ID, dir, base)
	}
	if base, _, ok := rows.TranslationBase(rel); ok {
		return formats.FillByFetchTime, st.EnqueueParse(ctx, tx, ev.Repo.ID, dir, base) // the long descriptions (Q-CUR-269)
	}
	return formats.FillByFetchTime, nil
}

// releaseDirOf finds the release directory a path belongs to: the longest directory above the path that has a stored release
// document. ok is false when none has one. rel is the path relative to the directory.
func releaseDirOf(ctx context.Context, st RemoteStore, repoID int64, p string) (dir, rel string, ok bool, err error) {
	cands := dirCandidates(p)
	rels, err := st.Releases(ctx, repoID, cands)
	if err != nil {
		return "", "", false, err
	}
	best := -1
	for _, r := range rels {
		if r.Document == rows.DocAbsent {
			continue
		}
		for i, c := range cands {
			if c == r.Dir && i > best {
				best = i
			}
		}
	}
	if best < 0 {
		return "", "", false, nil
	}
	dir = cands[best]
	if dir == "" {
		return "", p, true, nil
	}
	return dir, strings.TrimPrefix(p, dir+"/"), true, nil
}

// maxSuiteSegments bounds the name of a suite below dists/: "stable/updates" has two, and two more leave room for the layouts of
// third-party archives. It bounds what one request for an index of a directory without a stored release asks the upstream for, which
// otherwise grows with the depth of a path the caller chooses (R-DEB-021).
const maxSuiteSegments = 4

// dirCandidates lists the directories that can be the release directory of a path, the shortest first, as an archive's layout allows
// them (R-DEB-021): below dists/ the suite and every directory deeper, down to a suite of maxSuiteSegments segments (a suite may hold
// slashes, "stable/updates"); in a flat repository the directory of the file, which holds its release beside its indexes, for the
// Index of a *.diff directory the directory above it, and for a by-hash file the directory that holds by-hash/. Never more than
// maxSuiteSegments, whatever the depth of the path.
func dirCandidates(p string) []string {
	segs := strings.Split(p, "/")
	if segs[0] == dirDists {
		var out []string
		for i := 2; i < len(segs) && i <= 1+maxSuiteSegments; i++ {
			out = append(out, strings.Join(segs[:i], "/"))
		}
		return out
	}
	n := len(segs) - 1
	switch {
	case n >= 2 && segs[n-2] == DirByHash:
		n -= 2
	case n >= 1 && strings.HasSuffix(segs[n-1], ".diff"):
		n--
	}
	return []string{strings.Join(segs[:n], "/")}
}

// beyondSuite says whether a release directory lies below dists/ deeper than a suite can be: no archive holds a release there.
func beyondSuite(dir string) bool {
	return strings.HasPrefix(dir, dirDists+"/") && strings.Count(suiteOf(dir), "/") >= maxSuiteSegments
}

// Rewrite is the identity: the upstream's documents are passed through byte for byte, because quader never signs a remote's files and
// the client verifies them against the upstream's keys (R-DEB-019, Q-DEB-13).
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	return doc, nil
}

// RevalidationRequest is the HEAD that revalidates a release document no key of the remote verifies now (R-DEB-020, Q-DEB-42): the
// engine's conditional GET would be answered 304 and renew a release nothing may use, so the document is fetched whole, without
// validators. The HEAD is answered 200 and Unchanged says the document moved, which sends the GET that follows with no validators;
// a 304 can never mark a release verified. Every other document takes the engine's conditional GET.
func (a remoteAdapter) RevalidationRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string, _ formats.RemoteDocument, get *http.Request) (*http.Request, bool, error) {
	if !a.f.unverified(ctx, rc, p) {
		return nil, false, nil
	}
	req := get.Clone(ctx)
	req.Method = http.MethodHead
	return req, true, nil
}

// Unchanged says the document moved whenever this adapter asked: a release no key verifies is fetched again (see RevalidationRequest).
func (remoteAdapter) Unchanged(formats.Path, formats.RemoteDocument, *http.Response) bool {
	return false
}

// ProbeContent implements [formats.RemoteAdapter]: a package file is the whole of its version for its architecture, and the probe
// names it (R-REPO-065, Q-DEB-122).
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}
