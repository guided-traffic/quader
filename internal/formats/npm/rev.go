package npm

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// Rev is the `_rev` of a local package document and the `rev` of a successful write:
// "<rev_seq>-<first 32 hex characters of SHA-256 over the repository id, the
// package id and rev_seq>" (R-NPM-009). Clients treat it as opaque; the hash keeps
// a revision of one package from matching the same number of another, and a
// document of a restored installation from matching one of the old (R-NPM-047).
// rev_seq is packages.rev_seq, the one counter of the core.
func Rev(repoID int64, pkg formats.PackageID, rev formats.RevSeq) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%d", repoID, pkg, rev)))
	return fmt.Sprintf("%d-%x", rev, sum[:16])
}

// mergedRevPrefix starts the synthetic `_rev` of a virtual repository's merged document. rev_seq starts at 1 and never
// decreases (R-ARCH-009), so no revision of a local document starts with it, and a write recognises the merge's revision by its
// form alone (R-NPM-009, Q-NPM-68 (d)).
const mergedRevPrefix = "0-"

// MergedRev is the synthetic `_rev` of a merged document: "0-" and the first 32 hex characters of the merge fingerprint, the
// same on every replica for one merge (R-NPM-009, R-NPM-013).
func MergedRev(fingerprint [32]byte) string {
	return mergedRevPrefix + hex.EncodeToString(fingerprint[:16])
}

// isMergedRev reports whether rev has the form of [MergedRev].
func isMergedRev(rev string) bool {
	h, ok := strings.CutPrefix(rev, mergedRevPrefix)
	if !ok || len(h) != 32 {
		return false
	}
	_, err := hex.DecodeString(h)
	return err == nil && strings.ToLower(h) == h
}

// refuseMergedRev answers a write that a client sends through a virtual repository with the revision of the virtual repository's
// merged document (Q-NPM-68 (d)). pnpm 11 before 11.28.12 and 12 before 12.20.0 read the package with a plain GET and send its `_rev` back, so through a virtual
// repository they send the merge's, which no write can match: the write answers 400 npm_virtual_rev at once, a status neither
// retries, naming the deployment target, where the command works, instead of the 409 npm_stale_rev that pnpm 11 retries for
// about 70 seconds. rq is the request for the deployment target, the dispatcher's redirect of the write (R-REPO-021); a write
// addressed to a local repository and any other revision keep the exact check of R-NPM-009.
func refuseMergedRev(rq *formats.Request, rev string) error {
	if !isMergedRev(rev) {
		return nil
	}
	addressed, ok := formats.RefusalFrom(rq.Request)
	if !ok || addressed.Name == rq.Repo.Name {
		return nil
	}
	return errs.E(errs.Invalid, errs.CodeNPMVirtualRev, "The package was read through the virtual repository "+addressed.Name.String()+
		", whose merged document takes no write. Run the command again "+targetHint(rq)+".")
}

// targetHint names the deployment target in the refusal of [refuseMergedRev]: its registry address, which the client takes as
// --registry; only its key on a host bound to the virtual repository, whose links name no other repository; nothing on an endpoint
// with exposure rules, whose answers name no member (R-EP-018).
func targetHint(rq *formats.Request) string {
	switch {
	case rq.Endpoint.Rules:
		return "against its deployment target"
	case rq.Endpoint.Bound:
		return "against its deployment target, the repository " + rq.Repo.Name.String()
	}
	return "with --registry " + rq.Host.Links(rq).Registry(rq.Repo.Name) + ", its deployment target"
}
