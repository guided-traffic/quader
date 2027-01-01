package rpm

import (
	"bytes"
	"context"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The fill of a remote (R-RPM-015, R-RPM-016, R-API-081): what its hook reads of a fetched file before it is stored, and the record of a
// stored package file, a version of its package, so that the repository lists what was fetched through it as every other format does. A
// metadata file and any other file of the tree is no version. A package is named by the first that says something of it (Q-RPM-59,
// Q-RPM-20090):
//
//	the parsed row of its path ─▶ its own header, epoch included ─▶ its file name, with the mark rpm.unread
//	       a listed package          no row yet, or never               a header Quader does not read

var (
	_ formats.FillInspector         = remoteAdapter{}
	_ formats.FillStreamer          = remoteAdapter{}
	_ formats.UnlistedFillInspector = remoteAdapter{}
)

// InspectsFill implements [formats.FillInspector]: a package file, and every metadata file whose name carries its digest (remote_addresses.go);
// PrepareFill has the others.
func (a remoteAdapter) InspectsFill(p formats.Path) bool {
	return isPackagePath(p) || a.AddressedByDigest(p)
}

// InspectsUnlistedFill implements [formats.UnlistedFillInspector]: a package is read for its name and version alone, which its row says
// where there is one; BeforeArtifact announces the row's checksum then.
func (remoteAdapter) InspectsUnlistedFill(p formats.Path) bool { return isPackagePath(p) }

func isPackagePath(p formats.Path) bool {
	rp, ok := parsePath(p.Path)
	return ok && rp.isPackage()
}

// StreamsFill implements [formats.FillStreamer]: a package or a filelists is tens of megabytes, so it reaches the client while it arrives; a
// refusal, which only a metadata file meets, cuts that answer short, and every later request is told why (Q-REPO-726).
func (remoteAdapter) StreamsFill(formats.Path) bool { return true }

// InspectFill implements [formats.FillInspector]: the scan of a metadata file, the identity of a package.
func (a remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	rp, ok := parsePath(p.Path)
	switch {
	case ok && rp.isPackage():
		return a.f.inspectPackage(ctx, sp)
	case ok && isMetadataFile(rp):
		return nil, inspectMetadata(ctx, rc, rp, sp)
	}
	return nil, nil //nolint:nilnil // InspectsFill declares no other path
}

// propUnread marks a cached package whose header Quader's reader refuses, with the code an upload of it is refused with
// (formats.PropertyUnread, storage.md Q-STOR-8750).
const propUnread = "rpm." + formats.PropertyUnread

// unreadPackage is the payload of the fill of such a package.
type unreadPackage struct{ code string }

// inspectPackage reads the name and the <EVR> a package's header states, within the time of the limits. A header the reader refuses refuses
// no fill: the checksum of the metadata is the rule for a package (R-RPM-016).
func (f *Format) inspectPackage(ctx context.Context, sp formats.Spooled) (*formats.Inspection, error) {
	body, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	rctx, cancel := untrusted.DefaultLimits().Tighten(f.Descriptor().Limits).Context(ctx)
	defer cancel()
	pkg, err := rpmfile.Read(rctx, body)
	if err == nil {
		err = checkIdentity(pkg)
	}
	if err != nil {
		err = refusal(err)
		code, refused := untrusted.UnreadCode(err)
		if !refused {
			return nil, err // the request's end or the memory guard, which say nothing of the file
		}
		return &formats.Inspection{Payload: &unreadPackage{code: code}}, nil
	}
	return &formats.Inspection{Package: pkg.Name, Version: evrOf(pkg)}, nil
}

// checkIdentity refuses a name, version, release or architecture an upload is refused for (R-RPM-004), and text no version holds.
func checkIdentity(pkg *rpmfile.Package) error {
	if !rpmver.ValidName(pkg.Name) {
		return nameInvalid(pkg.Name)
	}
	if err := checkVersion(pkg); err != nil {
		return err
	}
	if evr := evrOf(pkg); !utf8.ValidString(evr) || !canonical(evr) {
		return errs.E(errs.Unprocessable, errs.CodeRPMMalformed,
			"The file is not an RPM package Quader reads: rpm package: header: the version holds a space, a control character or bytes that are no text.")
	}
	return nil
}

func canonical(evr string) bool {
	_, ok := (versionCanon{}).Canonical(evr)
	return ok
}

// commitFill links a package file a remote stored to its version, creating the version for its first file; the name's package row lock
// is taken first, as an upload's commit does.
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	rp, ok := parsePath(c.Path.Path)
	if !ok || !rp.isPackage() {
		return nil
	}
	name, version, unread, err := f.fillIdentity(ctx, tx, c)
	if err != nil {
		return err
	}
	if name != "" {
		if err := linkCached(ctx, c, name, version); err != nil {
			return err
		}
		// Its header is read after the answer, by a job (Q-RPM-43190).
		if st, ok := c.Data.(RemoteStore); ok && st != nil {
			if err := st.QueueDescribe(ctx, tx, c.Repo.ID, c.Item.ID, name); err != nil {
				return err
			}
		}
	}
	return markUnread(ctx, c, unread)
}

// linkCached links the item of c to the version of the package name.
func linkCached(ctx context.Context, c formats.CommitEvent, name, version string) error {
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	linked := false
	for _, v := range live {
		if v.Version == version {
			if err := c.Packages.LinkItem(ctx, c.Item, v.ID, v.LeadItem == 0); err != nil {
				return err
			}
			linked = true
			break
		}
	}
	if !linked {
		if _, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: version, DisplayVersion: version, LeadItem: &c.Item}); err != nil {
			return err
		}
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
}

// markUnread writes the mark of a package whose header was refused with code, and takes the mark of the bytes it replaced off another.
func markUnread(ctx context.Context, c formats.CommitEvent, code string) error {
	var props map[string]string
	if code != "" {
		props = map[string]string{propUnread: code}
	}
	if props == nil && !c.Replaced {
		return nil
	}
	return c.Packages.SetProperties(ctx, c.Item, props)
}

// digestOfRow is the digest of d of the type of the row's checksum, nil where d has none.
func digestOfRow(r rows.RemotePackage, d formats.Digests) []byte {
	switch r.ChecksumType {
	case "sha256":
		return d.SHA256
	case "sha512":
		return d.SHA512
	case "sha1":
		return d.SHA1
	}
	return nil
}

// fillIdentity is the package and version of a cached file, "" for none: those of the parsed row of its path at the commit, which may have
// come since the hook ran, else those of its header, else those of its name. A file held to a checksum is named by the row with that
// checksum alone. unread is the code the header was refused with, "" where a row names the file. Where the row the file was held to is
// gone, the file is to be inspected: [errs.DocumentChanged].
func (f *Format) fillIdentity(ctx context.Context, tx formats.Tx, c formats.CommitEvent) (name, version, unread string, err error) {
	if st, ok := c.Data.(RemoteStore); ok && st != nil {
		held := len(c.Verified.SHA256)+len(c.Verified.SHA512)+len(c.Verified.SHA1)+len(c.Verified.MD5) > 0
		if r, found, err := remotePackageRow(ctx, st, tx, c.Repo.ID, c.Path.Path); err == nil && found &&
			(!held || bytes.Equal(digestOfRow(r, c.Verified), r.Checksum)) {
			return r.Name, r.EVR, "", nil
		}
	}
	if c.Inspection == nil {
		return "", "", "", errs.DocumentChanged()
	}
	if c.Inspection.Package != "" {
		return c.Inspection.Package, c.Inspection.Version, "", nil
	}
	if u, ok := c.Inspection.Payload.(*unreadPackage); ok {
		unread = u.code
	}
	info := f.Classify(c.Path)
	return info.Package, info.Version, unread, nil
}

// removeCached takes the version of a cached package file out with its last file (R-API-081): a remote lists what it holds. While another
// architecture's file is stored the version stays, and that file leads it where the lead went. The version the file belonged to names the
// package, since the file's name may say another or none.
func (f *Format) removeCached(ctx context.Context, e formats.ItemsEvent) error {
	raised, settled := map[string]formats.PackageRef{}, map[formats.VersionID]bool{0: true}
	for _, it := range e.Items {
		if settled[it.Version] {
			continue // no version, or one another file of the event settled
		}
		settled[it.Version] = true
		pkg, ok, err := e.Packages.LockPackageOf(ctx, it.Version)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		raised[pkg.Name] = pkg
		kept, err := e.Packages.KeepVersion(ctx, it.Version)
		if err != nil {
			return err
		}
		if kept {
			continue // what the description job wrote stands per file (R-RPM-026): the removed file took its own along
		}
		if err := e.Packages.TrashOrDeleteVersion(ctx, it.Version, true); err != nil {
			return err
		}
	}
	for _, n := range sortedNames(raised) {
		if _, _, err := e.Packages.BumpRevision(ctx, raised[n]); err != nil {
			return err
		}
	}
	return nil
}
