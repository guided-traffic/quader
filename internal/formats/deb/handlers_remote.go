package deb

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// What a client sees of a remote repository (R-DEB-019 to R-DEB-022). Four routes serve other classes too and are answered here for
// the remote one (registerRemoteHandler); the routes of a flat repository and of a package file below dists/ are the remote class's alone.
func init() {
	for _, route := range []string{routeDists, routeByHash, routePoolGet} {
		registerRemoteHandler(route, func(f *Format) formats.HandlerFunc { return f.handleRemote })
	}
	registerRemoteHandler(routeMemberGet, func(f *Format) formats.HandlerFunc { return f.handleRemoteMember })
	for _, route := range []string{routeFlatRelease, routeFlatIndex, routeFlatFile, routeDistsFile} {
		registerHandler(route, func(f *Format) formats.HandlerFunc { return f.handleRemote })
	}
}

// debMember reads the deb member of a repository's stored document.
func debMember(config []byte) json.RawMessage {
	var doc struct {
		Deb json.RawMessage `json:"deb"`
	}
	_ = json.Unmarshal(config, &doc) //nolint:errcheck // a document the service stored reads; one written around it yields the defaults
	return doc.Deb
}

func errNotInRelease() error {
	return errs.E(errs.NotFound, errs.CodeDebNotInRelease, "The release of the repository does not list this file.")
}

// handleRemote answers a read of a remote repository: it decides the permission, then serves the file by what it is (R-DEB-021,
// R-DEB-022). Release documents and the files a release lists are metadata documents of the engine; by-hash files, patches and package
// files are artifacts it fills once.
func (f *Format) handleRemote(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	p := rq.Path.Path
	rp := analyzeRemote(p)
	// The routes of a flat repository match by path whatever the class (Q-DEB-45); a repository of another class holds no such file.
	if rp.kind == rkNone || rq.Repo.Class != formats.Remote {
		return errNoSuchFile()
	}
	info := f.Classify(rq.Path)
	// A package file is decided on its name and version, everything else on its path (R-DEB-003, R-DEB-004).
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: info.Package, Version: info.Version, Path: p, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	switch rp.kind {
	case rkNoHash:
		return errs.E(errs.NotFound, errs.CodeDebNotInRelease, "Only the SHA-256 and SHA-512 by-hash files of an archive are served.")
	case rkRelease, rkIndex:
		st, err := storeOf(rq.Host.FormatData(ID))
		if err != nil {
			return err
		}
		if rp.kind == rkRelease {
			if beyondSuite(rp.dir) {
				return errNoSuchFile()
			}
			return f.serveRelease(ctx, rq, w, st, rp)
		}
		return f.serveIndex(ctx, rq, w, st)
	}
	return f.serveContent(ctx, rq, w)
}

// handleRemoteMember is GET members/<member tag>/<path> of a remote whose upstream is a virtual repository of another Quader, whose index
// names its files so (R-DEB-022): a package file like any other of the upstream; nothing else lies below members/.
func (f *Format) handleRemoteMember(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if !isMemberFile(rq.Params.Get("path")) || analyzeRemote(rq.Path.Path).kind != rkContent {
		return errNoSuchFile()
	}
	return f.handleRemote(ctx, rq, w)
}

// serveContent serves an artifact: filled once under the engine's flight, verified against the digest the gate announces, served with
// ranges and conditional requests from the stored item, immutable (R-DEB-021, R-DEB-022).
func (f *Format) serveContent(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	mt := MediaType
	if !strings.HasSuffix(rq.Path.Path, ".deb") && !strings.HasSuffix(rq.Path.Path, ".udeb") {
		mt = "application/octet-stream"
	}
	if err := rq.Host.Remote().Artifact(ctx, rq, rq.Path, formats.Digests{}, immutableWriter{ResponseWriter: w, mediaType: mt}); err != nil {
		return err
	}
	// A HEAD of a package file names exactly one file of a version - the version of one architecture, the whole of it - and fetches
	// none of it: a probe (R-REPO-065, Q-DEB-122). The indexes and release documents a client reads first name whole components and
	// are none; a by-hash file has no package.
	probeFile(ctx, rq, rq.Path, f.Classify(rq.Path))
	return nil
}

// certsOf reads the certificates of deb.upstreamKeys; none for a remote without keys.
func certsOf(keys rows.UpstreamKeys) ([]openpgp.Certificate, error) {
	if !keys.Set() {
		return nil, nil
	}
	certs, err := openpgp.ParseStoredArchiveKeys([]byte(keys.Armored), openpgp.Limits{}, openpgp.KeyPolicy{AcceptExpired: keys.AcceptExpired})
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The upstream keys of the repository do not read.", errs.WithCause(err))
	}
	return certs, nil
}

// docView is a document as a response describes it: the digest of its bytes, when this replica's copy was fetched and the engine's
// Cache-Status. rowsMissing is the answer where no record of it is found (formats.RemoteDocument.RowsMissing).
type docView struct {
	sum         [32]byte
	fetchedAt   time.Time
	cacheStatus string
	rowsMissing error
}

// metadata fetches a metadata document through the engine and reads its bytes. A document the upstream does not have is the 404 of a
// negative entry, with the Cache-Status the engine rendered. A failed verification of a release is counted and written as the security
// event (R-DEB-020).
func (f *Format) metadata(ctx context.Context, rq *formats.Request, st RemoteStore, dir, p string) (docView, []byte, error) {
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: p}, "")
	if err == nil && doc.Status.Negative {
		err = errs.NotFoundBecause("the upstream has no such file", errs.WithHeader("Cache-Status", doc.Status.Header), errs.WithAsked(doc.AskedAt))
	}
	if err != nil {
		f.noteSignature(ctx, rq, st, dir, err)
		return docView{}, nil, err
	}
	body, err := doc.Bytes(ctx)
	if err != nil {
		return docView{}, nil, err
	}
	return docView{sum: doc.Digest, fetchedAt: doc.FetchedAt, cacheStatus: doc.Status.Header, rowsMissing: doc.RowsMissing()}, body, nil
}

// noteSignature counts a release that failed its verification and writes the security event, at most once an hour per directory for
// the cluster (Q-DEB-146).
func (f *Format) noteSignature(ctx context.Context, rq *formats.Request, st RemoteStore, dir string, err error) {
	reason := release.SignatureReason(err)
	if reason == "" {
		return
	}
	repo := rq.RepoRef()
	st.SignatureFailed(ctx, repo.ID, repo.Name.Project, repo.Name.Key, dir, reason)
}

func isNotFound(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Kind == errs.NotFound
}

// serveRelease serves InRelease, Release or Release.gpg of a directory, byte for byte as the upstream sent it (R-DEB-019). A Release
// and its Release.gpg are one pair: a request for either fetches both, and with keys the pair verifies before the answer. A suite for
// which the upstream has neither InRelease nor Release is recorded absent (Q-DEB-41).
func (f *Format) serveRelease(ctx context.Context, rq *formats.Request, w http.ResponseWriter, st RemoteStore, rp remotePath) error {
	set := SettingsOf(debMember(rq.Repo.Config))
	switch rp.doc {
	case FileInRelease:
		v, body, err := f.metadata(ctx, rq, st, rp.dir, rq.Path.Path)
		if err != nil {
			return f.absentOnMissing(ctx, rq, st, rp, FileRelease, err)
		}
		if set.UpstreamKeys != "" {
			if err := verifiedInRelease(ctx, st, rq.RepoRef().ID, rp.dir, v); err != nil {
				return err
			}
		}
		return writeDoc(rq, w, v, body, "text/plain; charset=utf-8")
	}
	relV, relBody, err := f.metadata(ctx, rq, st, rp.dir, joinDir(rp.dir, FileRelease))
	if err != nil {
		return f.absentOnMissing(ctx, rq, st, rp, FileInRelease, err)
	}
	sigV, sigBody, err := f.metadata(ctx, rq, st, rp.dir, joinDir(rp.dir, FileReleaseGPG))
	if err != nil {
		return err
	}
	if set.UpstreamKeys != "" {
		if err := f.verifyPair(ctx, rq, st, rp.dir, relV, relBody, sigBody, set); err != nil {
			return err
		}
	}
	if rp.doc == FileReleaseGPG {
		return writeDoc(rq, w, sigV, sigBody, "application/pgp-signature")
	}
	return writeDoc(rq, w, relV, relBody, "text/plain; charset=utf-8")
}

// verifiedInRelease fails closed for an InRelease no key of the remote verifies (R-DEB-020): the copy the engine served is answered only
// while the stored record of those same bytes carries a verifying fingerprint. A key change clears it, and so does the remote's job for a
// release past its Valid-Until once deb.acceptExpiredReleases is off (Q-DEB-91000), and the copy the engine still holds (fresh, or served stale after a refused refresh) answers 502 deb_upstream_signature_invalid until a release verifies again, as
// every other file of the directory does. Of an InRelease the object store did not take nobody wrote a record: that is its refusal.
func verifiedInRelease(ctx context.Context, st RemoteStore, repoID int64, dir string, v docView) error {
	have, err := st.Releases(ctx, repoID, []string{dir})
	if err != nil {
		return err
	}
	for _, r := range have {
		if r.Document == rows.DocInRelease && r.SHA256 == v.sum {
			if r.VerifiedBy != "" {
				return nil
			}
			return unverifiedRelease()
		}
	}
	return cmp.Or(v.rowsMissing, unverifiedRelease())
}

// unverifiedRelease is the 502 of a directory whose stored release carries no mark of a key (R-DEB-019, R-DEB-020).
func unverifiedRelease() error {
	return errs.E(errs.UpstreamFailed, errs.CodeDebUpstreamSignatureInvalid,
		"The stored release of this directory is not verified: no key of deb.upstreamKeys verifies it, or its Valid-Until has passed. "+
			"Nothing is served from the directory until a release verifies.")
}

// absentOnMissing answers the 404 of a release document and, where the upstream has neither InRelease nor Release for a dists/
// directory, records the suite absent so that the shadowing check can settle it (Q-DEB-41), with the earlier of the times the two were asked
// for. Only the upstream's answer has such a time: the miss of an offline remote records nothing, for it would outlive the offline mode.
func (f *Format) absentOnMissing(ctx context.Context, rq *formats.Request, st RemoteStore, rp remotePath, other string, err error) error {
	asked := errs.AskedAt(err)
	if asked.IsZero() || !strings.HasPrefix(rp.dir, dirDists+"/") {
		return err
	}
	_, _, oerr := f.metadata(ctx, rq, st, rp.dir, joinDir(rp.dir, other))
	then := errs.AskedAt(oerr)
	if then.IsZero() {
		return err
	}
	if aerr := st.RecordAbsent(ctx, rq.RepoRef().ID, rp.dir, upstreamURL(rq), rows.Earlier(asked, then)); aerr != nil {
		return aerr
	}
	return err
}

// verifyPair verifies a Release against its Release.gpg with the keys of the remote (R-DEB-019, R-DEB-020) and records the Release
// verified. A pair that does not verify is 502 deb_upstream_signature_invalid. The record's decision is the answer's: a Release older
// than the directory's floor is 502 deb_release_invalid and counted as a rollback, also when the engine serves the pair without storing
// it while the object store is unavailable (Q-DEB-173), one whose signer left the keys while it was verified is
// deb_upstream_signature_invalid (Q-DEB-133), and one of an address the repository has left meanwhile asks to retry (Q-DEB-45090).
func (f *Format) verifyPair(ctx context.Context, rq *formats.Request, st RemoteStore, dir string, rel docView, relBody, sigBody []byte, set Settings) error {
	keys := set.Keys()
	certs, err := certsOf(keys)
	if err != nil {
		return err
	}
	signer, err := openpgp.VerifyDetached(relBody, sigBody, certs, time.Now(), openpgp.Limits{})
	if err != nil {
		perr := releaseError(err, keys)
		f.noteSignature(ctx, rq, st, dir, perr)
		return perr
	}
	parsed, err := release.Parse(relBody)
	if err != nil {
		return releaseError(err, rows.UpstreamKeys{})
	}
	if err := checksOf(set, rq.RepoRef().Name.Project).suite(parsed, dir, time.Now()); err != nil {
		return err
	}
	repoID := rq.RepoRef().ID
	have, err := st.Releases(ctx, repoID, []string{dir})
	if err != nil {
		return err
	}
	for _, r := range have {
		if r.Document == rows.DocRelease && r.SHA256 == rel.sum && r.VerifiedBy != "" {
			return nil
		}
	}
	from := rows.Upstream{URL: upstreamURL(rq), Keys: keys, AcceptExpiredReleases: set.AcceptExpiredReleases}
	dec, err := st.RecordVerified(ctx, parsed.Record(repoID, dir, rows.DocRelease, rel.sum, signer, from))
	switch {
	case err != nil:
		return err
	case dec.RolledBack:
		f.replicaOf(rq.Host).met.rollback(rq.RepoRef().Name.String())
		return rolledBackRelease()
	case dec.Moved:
		return upstreamMoved()
	case !dec.Stored:
		return errs.E(errs.UpstreamFailed, errs.CodeDebUpstreamSignatureInvalid,
			"The settings that verified the upstream's release, its key in deb.upstreamKeys, deb.acceptExpiredKeys or deb.acceptExpiredReleases, changed while it was verified.")
	}
	return nil
}

// ensureRelease makes sure the directory has a stored release it may name files from: it fetches InRelease, else Release with its
// Release.gpg, through the engine, which verifies and records what it stores. It returns the release, and whether the upstream has one.
func (f *Format) ensureRelease(ctx context.Context, rq *formats.Request, st RemoteStore, dir string, set Settings) (docView, bool, error) {
	relV, _, err := f.metadata(ctx, rq, st, dir, joinDir(dir, FileInRelease))
	if err == nil {
		return relV, true, nil
	}
	if !isNotFound(err) {
		return docView{}, false, err
	}
	relV, relBody, err := f.metadata(ctx, rq, st, dir, joinDir(dir, FileRelease))
	if err != nil {
		if isNotFound(err) {
			return docView{}, false, nil
		}
		return docView{}, false, err
	}
	if set.UpstreamKeys != "" {
		_, sigBody, err := f.metadata(ctx, rq, st, dir, joinDir(dir, FileReleaseGPG))
		if err != nil {
			return docView{}, false, err
		}
		if err := f.verifyPair(ctx, rq, st, dir, relV, relBody, sigBody, set); err != nil {
			return docView{}, false, err
		}
	}
	return relV, true, nil
}

// serveIndex serves a file a release names (R-DEB-021): a metadata document at its plain path, served only while its SHA-256 is the
// one the stored release lists. A path the release does not list is 404 deb_not_in_release without a request to the upstream; an
// index of a directory without a stored release fetches the release first. A document that is not the listed file is fetched again;
// when the upstream's file is not the listed one either, 502 deb_index_mismatch and nothing new is stored.
func (f *Format) serveIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter, st RemoteStore) error {
	p := rq.Path.Path
	repoID := rq.RepoRef().ID
	set := SettingsOf(debMember(rq.Repo.Config))
	dir, rel, ok, err := releaseDirOf(ctx, st, repoID, p)
	if err != nil {
		return err
	}
	if !ok {
		if dir, rel, ok, err = f.discoverRelease(ctx, rq, st, p, set); err != nil || !ok {
			if err == nil {
				err = errNotInRelease()
			}
			return err
		}
	}
	if err := f.requireVerified(ctx, rq, st, dir, set); err != nil {
		return err
	}
	listed, found, err := st.ListedFile(ctx, nil, repoID, dir, rel)
	if err != nil {
		return err
	}
	if !found {
		if analyzeRemote(p).kind == rkIndex && strings.Contains(p, ".diff/") {
			// The Index of a pdiff directory that the release does not list: passed through (R-DEB-021).
			v, body, err := f.metadata(ctx, rq, st, dir, p)
			if err != nil {
				return err
			}
			return writeDoc(rq, w, v, body, contentTypeOf(p))
		}
		return errNotInRelease()
	}
	v, body, err := f.metadata(ctx, rq, st, dir, p)
	if err != nil {
		return err
	}
	if v.sum != listed.SHA256 {
		if v, body, err = f.exchangeIndex(ctx, rq, p, listed); err != nil {
			return err
		}
	}
	return writeDoc(rq, w, v, body, contentTypeOf(p))
}

// exchangeIndex reads the index the stored release lists from the upstream, outside the cache, when the stored document is another file
// (it is older than the release, or the other way round): the file is served when it is the listed one and verified against its hash,
// and the stored document is replaced when its period ends. The read is the engine's pass-through (Query): it takes a fetch slot and
// passes the circuit, concurrent reads of one path share one upstream request, and it is not made for the cache view, for
// Cache-Control: only-if-cached, offline, or for a caller who may not populate the repository (R-REPO-032, R-AUTHZ-008), who get the
// 502 of the window. At most maxIndexReads such bodies are held in a replica at once. The upstream's file that is not the listed one is
// the inconsistent upstream of R-DEB-021.
func (f *Format) exchangeIndex(ctx context.Context, rq *formats.Request, p string, listed rows.ReleaseFile) (docView, []byte, error) {
	mismatch := errs.E(errs.UpstreamFailed, errs.CodeDebIndexMismatch,
		"The upstream served an index that is not the file its release lists, or may not be asked for it now; nothing is stored.")
	if gate := f.replicaOf(rq.Host).indexReads; gate != nil {
		select {
		case gate <- struct{}{}:
			defer func() { <-gate }()
		case <-ctx.Done():
			return docView{}, nil, ctx.Err()
		}
	}
	res, err := rq.Host.Remote().Query(ctx, rq, formats.Query{Path: formats.Path{Path: p}})
	switch {
	case errors.Is(err, formats.ErrOffline), errs.KindOf(err) == errs.NotFound:
		return docView{}, nil, mismatch
	case err != nil:
		return docView{}, nil, err
	}
	if (listed.Size > 0 && int64(len(res.Body)) != listed.Size) || sha256.Sum256(res.Body) != listed.SHA256 {
		return docView{}, nil, mismatch
	}
	return docView{sum: listed.SHA256, fetchedAt: res.FetchedAt}, res.Body, nil
}

// discoverRelease finds the release directory of a path no directory has a stored release for: it asks for the release of each
// directory the layout allows (dirCandidates, at most four), the shortest first, and takes the first the upstream has. A miss is a
// negative entry of the engine, so the same path asks nothing again while it counts (R-DEB-021, R-REPO-028). A release the object store
// did not take, of which no directory has a record, is its refusal.
func (f *Format) discoverRelease(ctx context.Context, rq *formats.Request, st RemoteStore, p string, set Settings) (dir, rel string, ok bool, err error) {
	for _, cand := range dirCandidates(p) {
		v, found, err := f.ensureRelease(ctx, rq, st, cand, set)
		if err != nil {
			return "", "", false, err
		}
		if !found {
			continue
		}
		if d, r, ok, err := releaseDirOf(ctx, st, rq.RepoRef().ID, p); err != nil || ok {
			return d, r, ok, err
		}
		if v.rowsMissing != nil {
			return "", "", false, v.rowsMissing
		}
	}
	return "", "", false, nil
}

// requireVerified fails closed for a directory whose stored release no key of the remote verifies (R-DEB-020, Q-DEB-42): nothing
// names files from it until a release verifies. The release is asked for again, so a revalidation that the stored copy's period would
// delay still happens when the document has expired.
func (f *Format) requireVerified(ctx context.Context, rq *formats.Request, st RemoteStore, dir string, set Settings) error {
	if set.UpstreamKeys == "" {
		return nil
	}
	repoID := rq.RepoRef().ID
	r, found, err := st.Release(ctx, repoID, dir)
	if err != nil || (found && r.VerifiedBy != "") {
		return err
	}
	if _, _, err := f.ensureRelease(ctx, rq, st, dir, set); err != nil {
		return err
	}
	if r, found, err = st.Release(ctx, repoID, dir); err != nil || (found && r.VerifiedBy != "") {
		return err
	}
	return unverifiedRelease()
}

// contentTypeOf is the media type of a file of an archive by its name.
func contentTypeOf(p string) string {
	switch {
	case strings.HasSuffix(p, ".gz"):
		return "application/gzip"
	case strings.HasSuffix(p, ".xz"):
		return "application/x-xz"
	case strings.HasSuffix(p, ".bz2"):
		return "application/x-bzip2"
	case strings.HasSuffix(p, ".zst"):
		return "application/zstd"
	case strings.HasSuffix(p, ".lzma"):
		return "application/x-lzma"
	case strings.HasSuffix(p, "/Release.gpg") || p == FileReleaseGPG:
		return "application/pgp-signature"
	case strings.HasSuffix(p, "/Packages") || strings.HasSuffix(p, "/Sources") || strings.HasSuffix(p, "/Index"):
		return "text/plain; charset=utf-8"
	}
	return "application/octet-stream"
}

// writeDoc answers a document as it is: its bytes, an ETag of its SHA-256, the Last-Modified of this copy, and the Cache-Status of the
// engine. A conditional request that matches is answered 304. The cache rule is no-cache: a client asks again, and the answer is a 304
// while the document is the same.
func writeDoc(rq *formats.Request, w http.ResponseWriter, v docView, body []byte, contentType string) error {
	etag := `"` + hex.EncodeToString(v.sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Content-Type", contentType)
	h.Set("Cache-Control", "no-cache")
	if v.cacheStatus != "" {
		h.Set("Cache-Status", v.cacheStatus)
	}
	modified := v.fetchedAt.UTC().Truncate(time.Second)
	if !modified.IsZero() {
		h.Set("Last-Modified", modified.Format(http.TimeFormat))
	}
	notModified := false
	if inm := rq.Header.Get("If-None-Match"); inm != "" {
		notModified = ifNoneMatch(inm, etag)
	} else if ims, err := http.ParseTime(rq.Header.Get("If-Modified-Since")); err == nil && !modified.IsZero() {
		notModified = !modified.After(ims)
	}
	if notModified {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, err := w.Write(body)
		return err
	}
	return nil
}
