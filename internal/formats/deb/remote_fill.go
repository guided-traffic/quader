package deb

import (
	"context"
	"path"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// The binary package files a remote repository caches say what they are in their own control data, which is what dpkg installs them
// as. The fill reads it from the spooled file before the commit, so a stored file's version row holds the file's own version, with its
// epoch, from the moment it is stored, whether or not a parsed index lists it yet (R-DEB-022, R-DEB-036).

var (
	_ formats.FillInspector = remoteAdapter{}
	_ formats.FillStreamer  = remoteAdapter{}
)

// InspectsFill declares the hook for a binary package file outside dists/ (.deb, .udeb, .ddeb). A source package's files and
// everything below dists/ are stored as the upstream sent them.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	if analyzeRemote(p.Path).kind != rkContent {
		return false
	}
	switch path.Ext(p.Path) {
	case ".deb", ".udeb", ".ddeb":
		return true
	}
	return false
}

// StreamsFill: a package file may be hundreds of megabytes, so it reaches the client that leads the fetch while it arrives; the
// hook runs before the last bytes go out.
func (remoteAdapter) StreamsFill(formats.Path) bool { return true }

// InspectFill reads the control data of the spooled package file within the bounds of R-DEB-034, as an upload's (R-DEB-007). A file
// whose control data Quader's reader refuses is stored as before, with no inspection: it is described by the index row that lists it,
// if any (R-DEB-037). Whether the file is the one its index lists is decided in the commit (commitFill), which reads the index row.
func (a remoteAdapter) InspectFill(ctx context.Context, _ formats.RemoteContext, _ formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	ra, err := sp.ReaderAt()
	if err != nil {
		return nil, err
	}
	in, err := readPackage(ra, sp.Size(), a.f.Descriptor().Limits)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if e, ok := errs.As(err); ok && (e.Kind == errs.Unprocessable || e.Kind == errs.TooLarge) {
			return nil, nil //nolint:nilnil // no inspection: the file is stored as it came and described by its index row
		}
		return nil, err
	}
	return &formats.Inspection{Package: in.name(), Version: in.version(), Payload: in}, nil
}

// fillIdentity is the package and the version a package file a remote fetched is listed under (R-API-081): what its own control data
// declares (InspectFill), else what the newest parsed index row of its path lists. ok is false for a file neither names, and for a
// source package's file. A file whose control data names another package or version than the index row that lists its digest is not
// the file the signed index describes: it is refused with 502 upstream_package_mismatch and nothing is stored.
func fillIdentity(c formats.CommitEvent, e rows.Entry, listed bool) (name, version string, ok bool, err error) {
	in := inspected(c)
	if in == nil {
		if !listed || e.Architecture == "source" || e.Package == "" || e.Version == "" {
			return "", "", false, nil
		}
		return e.Package, e.Version, true, nil
	}
	if listed && e.SHA256 == digestOf(c.Digests.SHA256) && (e.Package != in.name() || e.Version != in.version()) {
		return "", "", false, errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch,
			"The upstream's index lists "+c.Path.Path+" as "+e.Package+" "+e.Version+", but the file declares "+in.name()+" "+in.version()+"; it is not stored.")
	}
	return in.name(), in.version(), true, nil
}

// inspected is the package file InspectFill read for the commit, nil when it read none.
func inspected(c formats.CommitEvent) *incoming {
	if c.Inspection == nil {
		return nil
	}
	in, _ := c.Inspection.Payload.(*incoming)
	return in
}
