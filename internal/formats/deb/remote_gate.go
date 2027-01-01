package deb

import (
	"context"
	"encoding/hex"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// checksumVerifyIfAvailable is the value of remote.integrity.checksumPolicy that compares the digests an upstream announces and stores
// a file nothing announces a digest for (R-REPO-041).
const checksumVerifyIfAvailable = "verify-if-available"

// archSource is the architecture the rows of a Sources index have.
const archSource = "source"

// checksumRequire is the value of remote.integrity.checksumPolicy that refuses a file nothing announces a digest for (R-REPO-041).
const checksumRequire = "require"

// availabilityOffline is the value of remote.availability.mode of a remote that asks its upstream nothing (R-REPO-030).
const availabilityOffline = "offline"

// AddressedByDigest says that a by-hash file is named by its digest, so the engine checks the digest BeforeArtifact announces for it
// whatever the checksum policy says (R-DEB-021).
func (a remoteAdapter) AddressedByDigest(p formats.Path) bool {
	return analyzeRemote(p.Path).kind == rkByHash
}

// BeforeArtifact is the road every file of a remote repository takes before the engine looks at or fetches it (R-DEB-022): a by-hash
// file is announced with the digest its path names, a package file with the digest and size the newest parsed index lists for its
// path. It is the gate of a remote member of a virtual repository as well (R-DEB-027).
func (a remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	d, _, err := a.BeforeArtifactWith(ctx, h, rq, p, formats.ServeFacts{})
	return d, err
}

// BeforeArtifactWith is [remoteAdapter.BeforeArtifact] for a caller that holds the rows the item lookup of the cached file read
// (have): they are the facts of the gate when they were read for this path's key, and the data port is asked otherwise. The facts
// returned are the ones the serve check is to use (R-DEB-022, R-ARCH-027); their package and version, with its epoch, are what the core
// holds the delivery rules against (R-DEB-036).
//
// A path no parsed index lists announces no digest: the engine stores the file unverified under the policy verify-if-available (and
// the format counts it, H-625) and refuses it under require with 502 upstream_digest_missing. A path below dists/ that is neither a
// by-hash file nor a patch is no artifact: the release names it.
func (a remoteAdapter) BeforeArtifactWith(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path, have formats.ServeFacts) (formats.Digests, formats.ServeFacts, error) {
	rp := analyzeRemote(p.Path)
	switch rp.kind {
	case rkByHash:
		sum, err := hex.DecodeString(rp.digest)
		if err != nil {
			return formats.Digests{}, have, errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
		}
		if rp.algo == HashSHA512 {
			return formats.Digests{SHA512: sum}, have, nil
		}
		return formats.Digests{SHA256: sum}, have, nil
	case rkNoHash:
		return formats.Digests{}, have, errs.E(errs.NotFound, errs.CodeDebNotInRelease, "Only the SHA-256 and SHA-512 by-hash files of an archive are served.")
	case rkContent:
	default:
		return formats.Digests{}, have, nil
	}
	repo := rq.RepoRef()
	key := a.f.ServeFactsKey(repo, p)
	facts := have.DebRemote
	if !have.For(key) {
		st, err := storeOf(h.FormatData(ID))
		if err != nil {
			return formats.Digests{}, have, err
		}
		e, found, err := st.EntryDigest(ctx, repo.ID, p.Path)
		if err != nil {
			return formats.Digests{}, have, err
		}
		if sc, ok := fileScopeOf(repo.ID, p.Path); !found && ok && awaitsParse(ctx, h, st, rq, p) {
			// No row lists the file, as after the cache cleanup took its index's rows (Q-STOR-788): the parse of the indexes that could
			// list it runs first, and their rows decide (Q-DEB-160).
			a.f.parseIndexesOf(ctx, a.f.replicaOf(h), st, sc, notFoundPeriod(rq))
			if e, found, err = st.EntryDigest(ctx, repo.ID, p.Path); err != nil {
				return formats.Digests{}, have, err
			}
		}
		facts = formats.ServeDebRemoteFacts{Known: found, SHA256: e.SHA256, Size: e.Size, Version: e.Version}
		if e.Architecture != archSource {
			facts.Package = e.Package // no rule reaches a source package's files (R-DEB-036)
		}
		// A request that fills nothing is no unverified fill: a read of the stored file, whose facts came with the item, and one that may not
		// make the remote ask its upstream.
		if s, ok := rq.Repo.Remote(); !found && ok && s.Integrity.ChecksumPolicy == checksumVerifyIfAvailable && mayAsk(ctx, h, st, rq, p) {
			a.f.replicaOf(h).met.unverifiedFill(repo.Name.String())
		}
	}
	current := formats.ServeFacts{Key: key, DebRemote: facts}
	if facts.Known {
		return formats.Digests{SHA256: facts.SHA256[:]}, current, nil
	}
	return formats.Digests{}, current, nil
}
