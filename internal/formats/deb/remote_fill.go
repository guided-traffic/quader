package deb

import (
	"context"
	"path"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The binary package files a remote repository caches say what they are in their own control data, which is what dpkg installs them
// as. The fill reads it from the spooled file before the commit, so a stored file's version row holds the file's own version, with its
// epoch, from the moment it is stored, whether or not a parsed index lists it yet (R-DEB-022, R-DEB-036).

var (
	_ formats.FillInspector = remoteAdapter{}
	_ formats.FillStreamer  = remoteAdapter{}
)

// InspectsFill declares the hook for a binary package file (.deb, .udeb, .ddeb), wherever the archive keeps it. A source package's files
// and an index file are stored as the upstream sent them.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	return analyzeRemote(p.Path).kind == rkContent && isBinaryPackage(path.Base(p.Path))
}

// StreamsFill: a package file may be hundreds of megabytes, so it reaches the client that leads the fetch while it arrives; the
// hook runs before the last bytes go out.
func (remoteAdapter) StreamsFill(formats.Path) bool { return true }

// propUnread marks a remote's package file an upload would refuse, with the upload's code (formats.PropertyUnread).
const propUnread = "deb." + formats.PropertyUnread

// unreadPackage is the payload of the fill of a file Quader's reader refuses: the code an upload of it is refused with.
type unreadPackage struct{ code string }

// InspectFill reads the control data of the spooled package file within the bounds of R-DEB-034, as an upload's (R-DEB-007). A file
// whose control data Quader's reader refuses is stored as before and marked with the refusal's code (propUnread, Q-DEB-1170): it is
// described by the index row that lists its digest, if any (R-DEB-037), and no copy brings it into a local repository. Whether the file is the
// one its index lists is decided in the commit (commitFill), which reads the index row.
func (a remoteAdapter) InspectFill(ctx context.Context, _ formats.RemoteContext, _ formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	ra, err := sp.ReaderAt()
	if err != nil {
		return nil, err
	}
	in, err := readPackage(ctx, ra, sp.Size(), a.f.Descriptor().Limits)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		code, refused := untrusted.UnreadCode(err)
		if !refused {
			return nil, err
		}
		return &formats.Inspection{Payload: &unreadPackage{code: code}}, nil
	}
	return &formats.Inspection{Package: in.name(), Version: in.version(), Payload: in}, nil
}

// fillIdentity is the package and the version a package file a remote fetched is listed under (R-API-081): what its own control data
// declares (InspectFill), else what the newest parsed index row of its path lists where the row's SHA-256 is the file's. ok is false for a
// file neither names, and for a source package's file. A file whose control data names another package or version than the index row that lists its digest is not
// the file the signed index describes: it is refused with 502 upstream_package_mismatch and nothing is stored.
func fillIdentity(c formats.CommitEvent, e rows.Entry, listed bool) (name, version string, ok bool, err error) {
	in := inspected(c)
	own := listed && e.SHA256 == digestOf(c.Digests.SHA256) // the row is of these bytes
	if in == nil {
		if !own || e.Architecture == archSource || e.Package == "" || e.Version == "" {
			return "", "", false, nil
		}
		return e.Package, e.Version, true, nil
	}
	if own && (e.Package != in.name() || e.Version != in.version()) {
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

// markUnread writes the mark of a file the fill's reader refused (propUnread), and takes the mark of the bytes it replaced off one it read.
func markUnread(ctx context.Context, c formats.CommitEvent) error {
	var props map[string]string
	if c.Inspection != nil {
		if u, ok := c.Inspection.Payload.(*unreadPackage); ok {
			props = map[string]string{propUnread: u.code}
		}
	}
	if props == nil && !c.Replaced {
		return nil
	}
	return c.Packages.SetProperties(ctx, c.Item, props)
}
