package npm

import (
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/remote"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The remote class (R-NPM-023 to R-NPM-027). The remote engine owns the request path,
// the freshness, the collapsing of concurrent fetches, the negative cache and the
// circuit (R-REPO-025 to R-REPO-031); this file is what npm adds to it: which request
// fetches a document, what a fetched document must be before it is stored, what is
// recorded of it in the transaction that stores it, how it is served, and which
// tarballs may be served.

// documentVariant is the variant npm stores: the full document, for both request
// variants (R-NPM-024). The abbreviated form is derived from it.
const documentVariant = "full"

// Remote returns the format's remote adapter.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

// remoteAdapter embeds the defaults of the contract: npm has no Volatile route that is passed
// through to an upstream (the audit goes through Exchange), so UpstreamQuery refuses.
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var _ formats.RemoteAdapter = remoteAdapter{}

// ProbeContent implements [formats.RemoteAdapter]: a version of npm is its tarball, which the probe names (R-REPO-065, Q-NPM-89).
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// target resolves a canonical path of a remote repository: the package, and whether it
// is the package document. Anything else the engine asks for is a tarball.
func (a remoteAdapter) target(p formats.Path) (n name.Name, document bool, err error) {
	info := a.f.Classify(p)
	if info.Package == "" {
		return name.Name{}, false, errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
	}
	n, err = name.Parse(info.Package)
	if err != nil {
		return name.Name{}, false, err
	}
	return n, p.Path == n.String(), nil
}

// UpstreamRequest maps a path to the upstream request: the document of a package by its
// name with %2f (R-NPM-024), a tarball by the path itself (R-REPO-043).
func (a remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if n, version, keys, ok := signaturePath(p.Path); ok {
		return signatureUpstreamRequest(ctx, rc.Upstream, n, version, keys)
	}
	_, document, err := a.target(p)
	if err != nil {
		return nil, err
	}
	return remote.Request(ctx, rc.Upstream, p.Path, document)
}

// AcceptResponse lets every 2xx response through: a media type that does not belong
// (an HTML page in place of a document) is refused by the engine's block list before a
// byte is stored (R-REPO-042), and a body that is no document by PrepareFill.
func (remoteAdapter) AcceptResponse(formats.Path, *http.Response) error { return nil }

// ExpectsType declares the media types of npm's two kinds of resource: a document is
// JSON, a tarball a gzip stream or an octet stream. None is on the default block list,
// so the declaration changes nothing today; it keeps the answer with the format when
// the list grows.
func (a remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	if _, _, _, ok := signaturePath(p.Path); ok {
		return strings.EqualFold(mediaType, "application/json")
	}
	_, document, err := a.target(p)
	if err != nil {
		return false
	}
	switch strings.ToLower(mediaType) {
	case "application/json", "application/vnd.npm.install-v1+json":
		return document
	case "application/octet-stream", "application/gzip", "application/x-gzip", "application/x-tar":
		return !document
	}
	return false
}

// PrepareFill checks a fetched document before anything is stored, outside every
// transaction (R-NPM-024): it is read once as a stream, and an invalid one is 502
// npm_invalid_upstream_document with the previous entry kept. It returns the facts
// OnFill records and the URL-map rows of the tarball URLs that are not the default
// (R-REPO-043).
func (a remoteAdapter) PrepareFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, variant string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	if _, _, keys, ok := signaturePath(p.Path); ok {
		// The keys and a version's attestations (R-SIG-028): checked before they are stored, recorded in no row of the format.
		doc, err := untrusted.ReadAll(io.NewSectionReader(body, 0, size), MaxDocumentBytes)
		if err != nil {
			return formats.Prepared{}, err
		}
		return formats.Prepared{}, checkSignatureDocument(doc, keys)
	}
	n, document, err := a.target(p)
	if err != nil || !document || variant != documentVariant {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "npm fills package documents of variant full only.", errs.WithCause(err))
	}
	doc, err := remote.Check(io.NewSectionReader(body, 0, size), n.String())
	if err != nil {
		return formats.Prepared{}, err
	}
	var maps []formats.URLMapping
	for _, v := range doc.Versions {
		file := TarballPath(n, v.Version)
		def, err := remote.URL(rc.Upstream, file, false)
		if err != nil {
			continue
		}
		if got := doc.Tarballs[v.Version]; got != def.String() {
			maps = append(maps, formats.URLMapping{Path: formats.Path{Path: file}, Upstream: got})
		}
	}
	if err := workmem.Hold(ctx, doc.Cost()); err != nil {
		return formats.Prepared{}, err
	}
	return formats.Prepared{Mappings: maps, Data: doc}, nil
}

// OnFill runs in the transaction that upserts the document's cache entry (R-NPM-024).
// The records of the document are written only when the upsert replaces the stored
// document: when the core keeps a stored entry that was fetched later, or the document
// is a stale copy of the stored one, the fill keeps the stored document, renews its
// freshness and changes no npm row, so the stored document and its records always
// describe one document, whichever fill commits last. Both are decided in the data port,
// under the lock of the package's record and against what is stored at that moment.
func (a remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	if _, _, keys, sig := signaturePath(ev.Path.Path); sig {
		// The keys and the attestations own no row; the signature store records what they carry, and checks again what other keys may decide.
		if !keys || ev.Digest == ev.StoredDigest {
			return formats.FillByFetchTime, nil
		}
		st, err := storeOf(ev.Data)
		if err != nil {
			return formats.FillByFetchTime, err
		}
		return formats.FillByFetchTime, st.KeysStored(ctx, tx, ev.Repo.ID)
	}
	doc, ok := ev.Prepared.Data.(*remote.Doc)
	if !ok {
		return formats.FillByFetchTime, errs.E(errs.Internal, errs.CodeInternal, "The fill carries no checked document.")
	}
	st, err := storeOf(ev.Data)
	if err != nil {
		return formats.FillByFetchTime, err
	}
	rep := a.f.replicaOfPort(ev.Data)
	res, err := st.ApplyFill(ctx, tx, rows.RemoteFill{
		RepoID: ev.Repo.ID, Name: doc.Name, DocSHA256: ev.Digest, DocModified: doc.Modified, FetchedAt: ev.FetchedAt, Upstream: ev.Upstream,
		Versions: doc.Versions, Search: doc.Search, Audit: rows.Audit{RepoKey: ev.Repo.Name.String()},
	})
	if err != nil {
		return formats.FillByFetchTime, err
	}
	if res.Superseded {
		return formats.FillKeepStored, nil
	}
	if res.Stale {
		rep.met.staleDocument(ev.Repo.Name.String())
		return formats.FillKeepStored, nil
	}
	rep.met.removedVersions(ev.Repo.Name.String(), len(res.Removed))
	// A refresh with new content evicts the merged documents that contain the package
	// early (R-REPO-020); nothing depends on the signal for correctness.
	decision := formats.FillByFetchTime
	if res.Newer {
		decision = formats.FillReplaceStored // the records are the newer document's: the entry follows them
	}
	// The registry signatures of the document are checked with the upstream's keys: the keys document is fetched in the background
	// once per metadata period (R-SIG-026, Q-SIG-33), whether or not a client asks the keys endpoint.
	if err := st.EnqueueSignatureFetch(ctx, tx, ev.Repo.ID, keysTarget, [32]byte{}, true); err != nil {
		return formats.FillByFetchTime, err
	}
	// The rows of the versions the repository cached follow the stored document: a deprecation the upstream added, and a version cached
	// before its row existed, are described by the job (R-NPM-050).
	if err := st.QueueDescribe(ctx, tx, ev.Repo.ID, doc.Name, true); err != nil {
		return formats.FillByFetchTime, err
	}
	return decision, ev.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(ev.Repo.ID, doc.Name))
}

// DropDocumentRows implements [formats.DocumentRowsDropper]: the package documents the cache cleanup removes take their records, the
// versions' facts and the search columns, in the cleanup's transaction (storage.md R-STOR-045, Q-STOR-787). The facts of a version
// whose tarball the repository holds stay (Q-STOR-788). The keys and the attestations own no row, and a path that is no package's
// full document recorded none.
func (a remoteAdapter) DropDocumentRows(ctx context.Context, tx formats.Tx, e formats.RemovedDocuments) error {
	var names []string
	for _, d := range e.Documents {
		if _, _, _, sig := signaturePath(d.Path.Path); sig || d.Variant != documentVariant {
			continue
		}
		if n, document, err := a.target(d.Path); err == nil && document {
			names = append(names, n.String())
		}
	}
	if len(names) == 0 {
		return nil
	}
	st, err := storeOf(e.Data)
	if err != nil {
		return err
	}
	if err := st.DropDocuments(ctx, tx, e.Repo.ID, names); err != nil {
		return err
	}
	// The search and the merged documents read the records: a removed document leaves both at once (R-REPO-020).
	for _, n := range names {
		if err := e.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(e.Repo.ID, n)); err != nil {
			return err
		}
	}
	return nil
}

// Rewrite renders a stored full document for one response of the repository the links
// belong to: every dist.tarball under its registry URL (R-NPM-025, R-REPO-043), every
// other member unchanged (R-NPM-027).
func (a remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, p formats.Path, doc []byte, links formats.LinkBuilder) ([]byte, error) {
	if _, _, _, ok := signaturePath(p.Path); ok {
		return doc, nil // the keys and the attestations carry no address of the upstream
	}
	n, _, err := a.target(p)
	if err != nil {
		return nil, err
	}
	return remote.Rewrite(doc, n.String(), remote.TarballPrefix(links.Repository(), n.String()))
}

// BeforeArtifact is the road every tarball of a remote repository takes (R-NPM-025,
// R-NPM-026): it returns the digests the document announced. With serveRemovedVersions
// (the default, Q-REPO-494) a cached tarball is served as it is cached, without asking the
// upstream, whatever the upstream deleted since. A tarball that is not cached, and with the
// switch false every tarball, waits for a current package document: one that is expired,
// was last validated before a restore, or does not know the version yet is revalidated
// first (one conditional request in one flight, whichever replicas ask), and with the switch
// false the removal marks then refuse a version the upstream withdrew (Q-NPM-13). When the
// upstream cannot be asked, a recorded version's stored facts decide. The cache view never
// contacts the upstream.
func (a remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	d, _, err := a.BeforeArtifactWith(ctx, h, rq, p, formats.ServeFacts{})
	return d, err
}

var _ formats.FactsGate = remoteAdapter{}

// BeforeArtifactWith is [remoteAdapter.BeforeArtifact] for a caller that holds the rows the item lookup of the cached tarball
// read (have): they are the facts of the gate when they were read for this tarball, and the data port is asked otherwise. The
// facts returned are the ones the serve check of the tarball is to use: those after the revalidation, when there was one.
func (a remoteAdapter) BeforeArtifactWith(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path, have formats.ServeFacts) (formats.Digests, formats.ServeFacts, error) {
	n, document, err := a.target(p)
	if err != nil || document {
		return formats.Digests{}, have, err
	}
	version, ok := VersionOfFile(n, lastSegment(p.Path), tarballSuffix)
	if !ok {
		return formats.Digests{}, have, errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
	}
	st, err := storeOf(h.FormatData(ID))
	if err != nil {
		return formats.Digests{}, have, err
	}
	repo := rq.RepoRef()
	key := formats.ServeKey{Kind: formats.ServeNPMRemote, Package: n.String(), Version: version}
	var facts rows.TarballFacts
	if have.For(key) {
		facts = tarballFactsOf(have)
		if !facts.RefuseRemoved {
			// The rows read with the cached tarball of a repository that serves removed versions (the default): it is served as
			// cached, and the digests are only compared with the stored ones (R-REPO-041), so an announcement the integrity check
			// could not use refuses nothing here.
			d, err := announcedDigests(facts)
			if err != nil {
				d = formats.Digests{}
			}
			return d, have, nil
		}
	} else if facts, err = st.TarballFacts(ctx, repo.ID, key.Package, key.Version); err != nil {
		return formats.Digests{}, have, err
	}
	// A tarball that is not cached, and a cached one of a repository that refuses removed versions (serveRemovedVersions false):
	// the document is revalidated first when it is not current, so that the digests, and the removal marks of R-NPM-026, are the
	// upstream's now (Q-NPM-13).
	refreshed := false
	if !rq.CacheView && (!facts.Known || !facts.DocStored || !facts.DocCurrent) {
		refreshed = true
		outcome := "revalidated"
		_, _, rerr := h.Remote().EnsureCurrent(ctx, rq, formats.Path{Path: n.String()}, documentVariant)
		switch {
		case rerr == nil:
		case facts.Known:
			outcome = "unreachable"
		default:
			return formats.Digests{}, have, rerr
		}
		a.f.replicaOf(h).met.revalidation(repo.Name.String(), outcome)
		if facts, err = st.TarballFacts(ctx, repo.ID, key.Package, key.Version); err != nil {
			return formats.Digests{}, have, err
		}
	}
	current := serveFactsOf(key, facts)
	current.Refreshed = refreshed
	if err := refuseRemoved(facts); err != nil {
		return formats.Digests{}, current, err
	}
	if !facts.Known {
		return formats.Digests{}, current, errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
	}
	d, err := announcedDigests(facts)
	return d, current, err
}

// refuseRemoved is the rule of R-NPM-026 for a repository that sets serveRemovedVersions false: a version the upstream's document
// no longer lists, and every version of a package the upstream withdrew, answer 404, cached or not. With the default true it
// refuses nothing (Q-REPO-494).
func refuseRemoved(facts rows.TarballFacts) error {
	if !facts.RefuseRemoved {
		return nil
	}
	if (facts.Known && !facts.Listed) || !facts.DocGone.IsZero() {
		return errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
	}
	return nil
}

// announcedDigests is what R-NPM-025 hands to the integrity check: the strongest digest of dist.integrity among those the
// spool computes (sha512, then sha256, then sha1), dist.shasum (SHA-1) only when dist.integrity carries none, so a legacy
// shasum a stronger digest outvotes refuses nothing. An integrity that announces sha384 and nothing the spool computes is
// refused: storing the tarball unchecked is what the rule forbids.
func announcedDigests(facts rows.TarballFacts) (formats.Digests, error) {
	if sum := remote.SHA512(facts.Integrity); sum != nil {
		return formats.Digests{SHA512: sum}, nil
	}
	if sum := remote.SHA256(facts.Integrity); sum != nil {
		return formats.Digests{SHA256: sum}, nil
	}
	if remote.HasSHA384(facts.Integrity) {
		return formats.Digests{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamDigestMissing,
			"The package document announces the tarball's integrity as sha384 only, which cannot be verified.")
	}
	if sum := remote.SHA1Integrity(facts.Integrity); sum != nil {
		return formats.Digests{SHA1: sum}, nil
	}
	return formats.Digests{SHA1: remote.SHA1(facts.Shasum)}, nil
}

// lastSegment is the last segment of a canonical path.
func lastSegment(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}
