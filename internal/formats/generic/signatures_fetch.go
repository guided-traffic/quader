package generic

import (
	"context"
	"encoding/hex"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// The signature files beside a file of a generic remote (R-GENERIC-023, signatures.md R-SIG-067, Q-GENERIC-3801): a remote no gate judges
// leaves them to its clients. Where a gate refuses a file whose upstream was not asked, the gate queues the job signature-fetch and the
// download waits for it:
//
//	GET x ──▶ gate: nothing passes, the upstream was not asked ──▶ job: GET x.asc, x.sig, … ──▶ stored, detected, checked ──▶ gate: x passes or is refused

var (
	_ formats.SignatureFetcher  = remoteAdapter{}
	_ formats.SignatureTargeter = remoteAdapter{}
)

// maxFetchTarget bounds a target, as the queue of the fetches does.
const maxFetchTarget = 1024

// SignatureTarget implements [formats.SignatureTargeter]: "<path>@sha256:<hex>". A signature file and a checksum file have none, nor has
// a path the queue would not take.
func (remoteAdapter) SignatureTarget(p string, sha256 [32]byte) (string, bool) {
	if _, _, signature := SignedFile(p); signature {
		return "", false
	}
	if _, _, checksum := sidecar.Split(p); checksum {
		return "", false
	}
	target := p + "@sha256:" + hex.EncodeToString(sha256[:])
	return target, len(target) <= maxFetchTarget
}

// FetchSignatures implements [formats.SignatureFetcher]: each signature file the upstream has beside the target's file is stored as a
// client's fetch stores it, and the commit hook detects it. An answer that is no file (missing, refused, an error page) is none; an
// upstream that does not answer ends the run, which the job tries again.
func (remoteAdapter) FetchSignatures(ctx context.Context, u discover.Upstream, target string) error {
	i := strings.LastIndex(target, "@sha256:")
	if i <= 0 {
		return nil
	}
	for _, suffix := range signatureSuffixes() {
		if _, _, err := u.Artifact(ctx, target[:i]+suffix, 0); err != nil && !noSuchFile(err) {
			return err
		}
	}
	return nil
}

// noSuchFile reports whether the upstream answered a path with something that is no file to store. Object stores answer 403 for a name
// they do not have.
func noSuchFile(err error) bool {
	e, ok := errs.As(err)
	if !ok {
		return false
	}
	switch e.Code {
	case errs.CodeNotFound, errs.CodeUpstreamAuthFailed, errs.CodeUpstreamUnexpectedStatus, errs.CodeUpstreamContentTypeBlocked,
		errs.CodeUpstreamItemTooLarge:
		return true
	}
	return isMoved(err)
}
