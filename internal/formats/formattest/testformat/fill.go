package testformat

import (
	"bytes"
	"context"
	"crypto/sha256"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// The test format's remote checks every tarball and signature file it fetched before it is stored (formats.FillInspector): its files
// are reproducible, a tarball the one Tarball builds of its name and version and a signature file SignatureSample, so other bytes under
// a file's name are refused and nothing is stored, as a format's own check of a fill refuses them (check 28, R-REPO-041). The gate
// announces no digest, so this check is the one that holds a fill.

var _ formats.FillInspector = remoteAdapter{}

// InspectsFill declares the check for a tarball and a signature file, but under FillTakesOtherBytes.
func (a remoteAdapter) InspectsFill(p formats.Path) bool {
	_, ok := a.built(p)
	return ok && !a.f.has(string(FillTakesOtherBytes))
}

// InspectFill refuses a file that is not the one the test format builds for its path with 502 upstream_integrity_mismatch. It reads
// the spool's size and SHA-256 alone, and records nothing: the commit lists the version as a fetched file's.
func (a remoteAdapter) InspectFill(_ context.Context, _ formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	want, _ := a.built(p)
	if a.f.marksUnread() && strings.HasSuffix(p.Path, ".tgz") {
		return a.f.inspectMarked(p, sp)
	}
	if sum := sha256.Sum256(want); sp.Size() != int64(len(want)) || !bytes.Equal(sp.Digests().SHA256, sum[:]) {
		code := errs.CodeUpstreamIntegrityMismatch
		if a.f.has(string(FillRefusesAsUpstream)) {
			code = errs.CodeUpstreamError
		}
		return nil, errs.E(errs.UpstreamFailed, code, "The upstream's file "+p.Path+" is not the one its name names; it is not stored.")
	}
	return nil, nil //nolint:nilnil // accepted, nothing to record
}

// built is the file the test format builds for p: a tarball of the name and version Classify reads from its path, or the signature
// file; false for any other path.
func (a remoteAdapter) built(p formats.Path) ([]byte, bool) {
	if strings.HasSuffix(p.Path, SignatureSuffix) {
		return SignatureSample(), true
	}
	if !strings.HasSuffix(p.Path, ".tgz") || !strings.Contains(p.Path, "/-/") {
		return nil, false
	}
	info := a.f.Classify(p)
	if info.Package == "" || info.Version == "" {
		return nil, false
	}
	return Tarball(info.Package, info.Version), true
}

// unreadBindingRemote is the remote adapter with BindsUnreadFill.
type unreadBindingRemote struct{ remoteAdapter }

func (r unreadBindingRemote) BindsFill(p formats.Path) bool { return r.InspectsFill(p) }

func (unreadBindingRemote) InspectsUnlistedFill(formats.Path) bool { return true }
