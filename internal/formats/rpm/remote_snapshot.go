package rpm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// The snapshot of a root (R-RPM-016, R-RPM-017, Q-RPM-20, Q-RPM-55): repomd.xml and its repomd.xml.asc are two documents of the remote
// engine, each fetched in the remote's period, and one pair of the remote. A request for either reads both through the engine; a pair
// that is not the stored one is read and, with rpm.upstreamKeys, verified, and only then stored as the root's snapshot, in its row of
// rpm_remote_roots with the bytes of both. The remote serves the stored pair and nothing else, so a client never meets a repomd.xml
// beside the signature of another, and a pair the keys refuse never replaces the one they verified.
//
//	engine pair == snapshot, same keys ─▶ the snapshot, a refusal recorded before taken back
//	engine pair == snapshot, new keys   ─▶ the snapshot once a key verifies it, with the time it was stored
//	engine pair verifies (or no keys)   ─▶ stored as the snapshot; a changed repomd.xml enqueues rpm-remote-parse, and one older than the
//	                                       newest stored is named as such in the index state (Q-RPM-60590)
//	engine pair refused, snapshot held  ─▶ the snapshot, its refusal recorded (the keys the signature names), which the index state
//	                                       of the remote shows (state.go)
//	engine pair refused, none held      ─▶ 502 rpm_upstream_signature_invalid, or upstream_error for a repomd.xml that does not read
//	                                       or that sends a client to another server

// upstreamKeys are the certificates of rpm.upstreamKeys, the setting's text, whether rpm.acceptExpiredKeys takes a key that has expired
// since, and the SHA-256 a stored pair is held under: that of the text, "" for none, and another one with rpm.acceptExpiredKeys, so that a
// pair verified under the setting is verified again once it is switched off (Q-RPM-14500).
type upstreamKeys struct {
	text          string
	acceptExpired bool
	certs         []openpgp.Certificate
	sum           [32]byte
}

// acceptExpiredSum is what the sum of the keys of a remote with rpm.acceptExpiredKeys covers after their text.
const acceptExpiredSum = "\nacceptExpiredKeys"

func (k upstreamKeys) set() bool { return len(k.certs) > 0 }

// keysOf reads rpm.upstreamKeys and rpm.acceptExpiredKeys of the rpm member of a repository document.
func keysOf(member json.RawMessage) (upstreamKeys, error) {
	var m struct {
		UpstreamKeys  *string `json:"upstreamKeys"`
		AcceptExpired bool    `json:"acceptExpiredKeys"`
	}
	if len(member) > 0 {
		_ = json.Unmarshal(member, &m) //nolint:errcheck // a member the service stored reads; one written around it has no keys
	}
	text := ""
	if m.UpstreamKeys != nil {
		text = strings.TrimSpace(*m.UpstreamKeys)
	}
	out := upstreamKeys{text: text, sum: sha256.Sum256([]byte(text))}
	if text == "" {
		return out, nil
	}
	if m.AcceptExpired {
		out.acceptExpired, out.sum = true, sha256.Sum256([]byte(text+acceptExpiredSum))
	}
	certs, err := openpgp.ParseStoredArchiveKeys([]byte(text), openpgp.Limits{}, openpgp.KeyPolicy{AcceptExpired: m.AcceptExpired})
	if err != nil {
		return upstreamKeys{}, errs.E(errs.Internal, errs.CodeInternal, "The upstream keys of the repository do not read.", errs.WithCause(err))
	}
	out.certs = certs
	return out, nil
}

// fetchedPair is the pair the engine holds of a root: repomd.xml and its signature, nil when the upstream has none.
type fetchedPair struct {
	repoMD, sig       []byte
	repoMDSum, sigSum [32]byte
	fetchedAt         time.Time
	cacheStatus       string
}

// snapshot is the root's pair the remote serves to a request (see the comment at the top of the file).
func (f *Format) snapshot(ctx context.Context, rq *formats.Request, root string) (rows.RemoteRoot, string, error) {
	st, err := remotePortOf(rq.Host.FormatData(ID))
	if err != nil {
		return rows.RemoteRoot{}, "", err
	}
	keys, err := keysOf(rpmMember(rq.Repo.Config))
	if err != nil {
		return rows.RemoteRoot{}, "", err
	}
	settings, _ := rq.Repo.Remote()
	return takeSnapshot(ctx, st, rq.RepoRef().ID, settings.URL, root, keys, func(ctx context.Context) (fetchedPair, error) {
		return fetchPair(ctx, rq, root)
	})
}

// backgroundSnapshot is the root's pair read through a background upstream (the catalogue, the shadowing check): the same pair a
// request reads, through the same engine and periods.
func backgroundSnapshot(ctx context.Context, st RemoteStore, u discover.Upstream, repoID int64, root string) (rows.RemoteRoot, error) {
	keys, err := keysOf(u.Settings())
	if err != nil {
		return rows.RemoteRoot{}, err
	}
	snap, _, err := takeSnapshot(ctx, st, repoID, u.Base().String(), root, keys, func(ctx context.Context) (fetchedPair, error) {
		return fetchPairBackground(ctx, u, root)
	})
	return snap, err
}

// takeSnapshot decides which pair a root serves: the stored one, or the fetched one once it verifies (see the top of the file). upstream
// is the address fetch asks.
func takeSnapshot(
	ctx context.Context, st RemoteStore, repoID int64, upstream, root string, keys upstreamKeys,
	fetch func(context.Context) (fetchedPair, error),
) (rows.RemoteRoot, string, error) {
	pair, ferr := fetch(ctx)
	stored, found, err := st.RemoteRoot(ctx, nil, repoID, root)
	if err != nil {
		return rows.RemoteRoot{}, "", err
	}
	if ferr != nil {
		// An upstream that cannot be asked serves the stored pair (R-REPO-031); one that has no such root answers its 404.
		if found && !errs.IsUpstreamNotFound(ferr) {
			return stored, "", nil
		}
		return rows.RemoteRoot{}, "", ferr
	}
	if found && stored.RepoMDSHA256 == pair.repoMDSum && stored.SignatureSHA256 == pair.sigSum {
		stored, err = keepUnchanged(ctx, st, repoID, stored, keys)
		return stored, pair.cacheStatus, err
	}
	cand, verr := checkPair(root, pair, keys)
	if verr == nil {
		return storeSnapshot(ctx, st, repoID, upstream, cand, pair.cacheStatus)
	}
	if !found {
		return rows.RemoteRoot{}, "", verr
	}
	stored, err = keepStored(ctx, st, repoID, stored, keys, refusalOf(verr, pair.sig))
	return stored, "", err
}

// keepUnchanged serves the stored pair the upstream still answers: verified again under other keys, which leaves the time it was stored,
// and without the refusal of a pair the upstream sent in between.
func keepUnchanged(ctx context.Context, st RemoteStore, repoID int64, stored rows.RemoteRoot, keys upstreamKeys) (rows.RemoteRoot, error) {
	stored, err := underKeys(ctx, st, repoID, stored, keys)
	if err != nil || !stored.Refusal.Set() {
		return stored, err
	}
	if err := st.ClearRemoteRootRefusal(ctx, repoID, stored.Root, stored.RepoMDSHA256); err != nil {
		return rows.RemoteRoot{}, err
	}
	stored.RefusedAt, stored.Refusal = time.Time{}, rows.Refusal{}
	return stored, nil
}

// underKeys is the stored pair under the keys now in force: as it is where they verified it, else once one of them does.
func underKeys(ctx context.Context, st RemoteStore, repoID int64, stored rows.RemoteRoot, keys upstreamKeys) (rows.RemoteRoot, error) {
	if stored.KeysSHA256 == keys.sum {
		return stored, nil
	}
	signer, err := verifyPair(stored.RepoMD, stored.Signature, keys)
	if err != nil {
		return rows.RemoteRoot{}, err
	}
	if err := st.SetRemoteRootKeys(ctx, repoID, stored.Root, stored.RepoMDSHA256, keys.sum, signer); err != nil {
		return rows.RemoteRoot{}, err
	}
	stored.KeysSHA256, stored.SignedBy = keys.sum, signer
	return stored, nil
}

// storeSnapshot stores a verified pair as the root's snapshot, unless a request that read a later pair stored that first.
func storeSnapshot(ctx context.Context, st RemoteStore, repoID int64, upstream string, cand rows.RemoteRoot, cacheStatus string) (rows.RemoteRoot, string, error) {
	taken, err := st.PutRemoteRoot(ctx, nil, repoID, upstream, cand)
	if err != nil || taken {
		return cand, cacheStatus, err
	}
	stored, found, err := st.RemoteRoot(ctx, nil, repoID, cand.Root)
	if err != nil || !found {
		return cand, cacheStatus, err
	}
	return stored, cacheStatus, nil
}

// keepStored serves the stored pair after a fetched one was refused, and records why: a stored pair verified under other keys is served
// only while a key now in force verifies it.
func keepStored(ctx context.Context, st RemoteStore, repoID int64, stored rows.RemoteRoot, keys upstreamKeys, why rows.Refusal) (rows.RemoteRoot, error) {
	stored, err := underKeys(ctx, st, repoID, stored, keys)
	if err != nil {
		return rows.RemoteRoot{}, err
	}
	if !why.Equal(stored.Refusal) {
		if err := st.RefuseRemoteRoot(ctx, repoID, stored.Root, why); err != nil {
			return rows.RemoteRoot{}, err
		}
		stored.Refusal = why
	}
	return stored, nil
}

// fetchPairBackground reads a root's pair through a background upstream, each document in its period.
func fetchPairBackground(ctx context.Context, u discover.Upstream, root string) (fetchedPair, error) {
	md, found, asked, err := discover.AskDocument(ctx, u, repoMDPath(root), "")
	if err != nil {
		return fetchedPair{}, err
	}
	if !found {
		return fetchedPair{}, errs.NotFoundBecause("the upstream has no repomd.xml in "+rootName(root), errs.WithAsked(asked))
	}
	out := fetchedPair{repoMD: md, repoMDSum: sha256.Sum256(md), fetchedAt: time.Now()}
	sig, found, err := u.Document(ctx, repoMDPath(root)+".asc", "")
	switch {
	case err != nil:
		return fetchedPair{}, err
	case found:
		out.sig, out.sigSum = sig, sha256.Sum256(sig)
	}
	return out, nil
}

// fetchPair reads a root's repomd.xml and its signature through the engine, each in its period. A repomd.xml the upstream does not have
// is the 404 of a negative entry; a signature it does not have is none.
func fetchPair(ctx context.Context, rq *formats.Request, root string) (fetchedPair, error) {
	md, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: repoMDPath(root)}, "")
	if err == nil && md.Status.Negative {
		err = errs.NotFoundBecause("the upstream has no repomd.xml in "+rootName(root), errs.WithHeader("Cache-Status", md.Status.Header))
	}
	if err != nil {
		return fetchedPair{}, err
	}
	body, err := md.Bytes(ctx)
	if err != nil {
		return fetchedPair{}, err
	}
	out := fetchedPair{repoMD: body, repoMDSum: md.Digest, fetchedAt: md.FetchedAt, cacheStatus: md.Status.Header}
	sig, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: repoMDPath(root) + ".asc"}, "")
	switch {
	case err == nil && sig.Status.Negative, errs.KindOf(err) == errs.NotFound:
		return out, nil
	case err != nil:
		return fetchedPair{}, err
	}
	if out.sig, err = sig.Bytes(ctx); err != nil {
		return fetchedPair{}, err
	}
	out.sigSum = sig.Digest
	return out, nil
}

// rootName names a root in a sentence: the repository's top for "".
func rootName(root string) string {
	if root == "" {
		return "the top of the tree"
	}
	return root
}

// checkPair reads a fetched pair and, with keys, verifies it (R-RPM-016, R-RPM-017): the snapshot it would store, or why it is refused.
func checkPair(root string, p fetchedPair, keys upstreamKeys) (rows.RemoteRoot, error) {
	md, err := readRepoMD(p.repoMD)
	if err != nil {
		return rows.RemoteRoot{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
			"The upstream's repomd.xml of "+rootName(root)+" "+refusedFor(err), errs.WithCause(err), errs.WithOwnRule())
	}
	signer, err := verifyPair(p.repoMD, p.sig, keys)
	if err != nil {
		return rows.RemoteRoot{}, err
	}
	made, _ := IndexTime(md)
	if made.After(p.fetchedAt.Add(maxMadeAhead)) {
		made = time.Time{}
	}
	return rows.RemoteRoot{
		Root: root, RepoMD: p.repoMD, Signature: p.sig, RepoMDSHA256: p.repoMDSum, SignatureSHA256: p.sigSum, KeysSHA256: keys.sum,
		SignedBy: signer, Revision: truncate(md.Revision, 1024), FetchedAt: p.fetchedAt, MadeAt: made,
	}, nil
}

// verifyPair verifies repomd.xml with its signature and the keys; without keys it verifies nothing and names no signer.
func verifyPair(repoMD, sig []byte, keys upstreamKeys) (string, error) {
	if !keys.set() {
		return "", nil
	}
	if sig == nil {
		return "", signatureInvalid("the upstream serves no repomd.xml.asc beside it")
	}
	signer, err := openpgp.VerifyDetached(repoMD, sig, keys.certs, time.Now(), openpgp.Limits{})
	if err != nil {
		var ve *openpgp.VerifyError
		if !errors.As(err, &ve) {
			return "", signatureInvalid("its repomd.xml.asc does not read")
		}
		return "", signatureInvalid(ve.Detail + namedKeys(sig))
	}
	return signer, nil
}

// signatureInvalid is the 502 of a pair no key of rpm.upstreamKeys verifies, with no verified pair stored (R-RPM-017).
func signatureInvalid(why string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeRPMUpstreamSignatureInvalid,
		"No key of rpm.upstreamKeys verifies the upstream's repomd.xml: "+why+".")
}

// maxNamedKeys bounds the keys of a signature a refusal names.
const maxNamedKeys = 4

// keyIDDigits is the length of a key ID in hexadecimal digits; a fingerprint is longer.
const keyIDDigits = 16

// keysNamedBy are the keys a signature names, by their fingerprints, or by the key ID where a packet names no fingerprint (every
// version 3 packet, a version 4 packet of an RFC 4880 signer), in upper-case hexadecimal digits: which key the upstream signs with now, so
// that an administrator can add it (R-RPM-017, Q-RPM-90).
func keysNamedBy(sig []byte) []string {
	facts, err := untrusted.OpenPGPSignatureFacts(sig)
	if err != nil {
		return nil
	}
	var out []string
	for _, s := range facts {
		id := s.Fingerprint
		if len(id) == 0 {
			id = s.KeyID
		}
		if len(id) > 0 {
			out = append(out, strings.ToUpper(hex.EncodeToString(id)))
		}
	}
	return out
}

// namedKeys is the clause that names the keys of a signature (keysNamedBy).
func namedKeys(sig []byte) string {
	keys := keysNamedBy(sig)
	if len(keys) == 0 {
		return ""
	}
	named := make([]string, 0, maxNamedKeys+1)
	for i, k := range keys {
		switch {
		case i == maxNamedKeys:
			return "; the signature names " + strings.Join(append(named, "…"), ", ")
		case len(k) > keyIDDigits:
			named = append(named, "the key "+k)
		default:
			named = append(named, "the key ID "+k)
		}
	}
	return "; the signature names " + strings.Join(named, ", ")
}

// refusalOf is what a refusal of a fetched pair is recorded with: its code, its sentence and, where no key verified the pair, the keys its
// signature names.
func refusalOf(err error, sig []byte) rows.Refusal {
	out := rows.Refusal{Code: errs.CodeUpstreamError, Detail: truncate(detailOf(err), 2048)}
	if e, ok := errs.As(err); ok && e.Code == errs.CodeRPMUpstreamSignatureInvalid {
		out.Code = e.Code
		if keys := keysNamedBy(sig); len(keys) > 0 {
			out.Keys = keys[:min(len(keys), maxNamedKeys)]
		}
	}
	return out
}

// detailOf is an error's detail, its text for an error that is none of internal/errs.
func detailOf(err error) string {
	if e, ok := errs.As(err); ok && e.Detail != "" {
		return e.Detail
	}
	return err.Error()
}

// truncate cuts s to at most n bytes, at a rune's start.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xc0 == 0x80 {
		n--
	}
	return s[:n]
}

// FetchRoot takes a root's snapshot through a background upstream, as a request for its repomd.xml does: the job rpm-remote-parse calls
// it for a root of a virtual repository's rpm.paths the remote has not served yet (R-RPM-018).
func FetchRoot(ctx context.Context, st RemoteStore, up discover.Upstream, repoID int64, root string) error {
	_, err := backgroundSnapshot(ctx, st, up, repoID, root)
	return err
}

// SnapshotRoot reads a root's repomd.xml through a background upstream as a request does (takeSnapshot): the stored snapshot, or the
// upstream's once it verifies; the stored one when the upstream cannot be asked. A virtual repository's build merges a remote member's
// root from it (R-RPM-021). An upstream without the root answers its 404.
func SnapshotRoot(ctx context.Context, st RemoteStore, up discover.Upstream, repoID int64, root string) ([]byte, error) {
	snap, err := backgroundSnapshot(ctx, st, up, repoID, root)
	return snap.RepoMD, err
}

// ReadRootFile reads a file of a remote's tree through a background upstream: a metadata file whose name carries its digest as an
// artifact, held to it, any other as a document of the period, held by PrepareFill to the checksum its root's snapshot names. found is
// false when the upstream does not have it; an artifact above max is stored and answers a nil body.
func ReadRootFile(ctx context.Context, up discover.Upstream, p string, max int64) ([]byte, bool, error) {
	if rp, ok := parsePath(p); ok && isMetadataFile(rp) && hashedName(rp.file) {
		return up.Artifact(ctx, p, max)
	}
	return up.Document(ctx, p, "")
}
