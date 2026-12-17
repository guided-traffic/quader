package apk

import (
	"bytes"
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// The check and the record of a package file a remote fetched (R-APK-015, Q-APK-36): InspectFill reads the file as an upload is read and
// holds its identity to the rows of its directory's stored indexes before anything is stored; the commit gives it its version, its
// properties and its row in apk_packages, as an upload's, without a claim and without marking the directory, whose indexes are the
// upstream's.

var (
	_ formats.FillInspector = remoteAdapter{}
	_ formats.FillStreamer  = remoteAdapter{}
)

// InspectsFill declares the hook for a package file.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	ap, ok := parsePath(p.Path)
	return ok && ap.kind == kindPackage
}

// StreamsFill: a package may be tens of megabytes, so it reaches the client that leads the fetch while it arrives; the hook runs before
// the last bytes go out.
func (remoteAdapter) StreamsFill(formats.Path) bool { return true }

// InspectFill reads the spooled package within the format's bounds (R-APK-003, R-APK-004) and refuses with 502 apk_identity_mismatch,
// so that nothing is stored, a file that is no package Quader reads, one that is not the package its file name names, and one whose
// identity no row of its directory's stored indexes names for that name and version: the identity is what apk itself checks (a v2
// package's SHA-1, H-4025). Its architecture is not held to the directory, whose name an upstream chooses (Q-APK-51).
func (a remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	ap, ok := parsePath(p.Path)
	if !ok || ap.kind != kindPackage {
		return nil, nil //nolint:nilnil // no package: nothing to inspect
	}
	rd, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rd.Close() }()
	in, err := readPackage(readerCtx{ctx: ctx, r: rd}, a.f.Descriptor().Limits)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if e, ok := errs.As(err); ok && (e.Kind == errs.Internal || e.Kind == errs.Unavailable) {
			return nil, err
		}
		return nil, identityMismatch(p.Path, "is no apk package Quader reads", err)
	}
	if err := in.checkName(ap); err != nil {
		return nil, identityMismatch(p.Path, "is not the package its file name names", err)
	}
	st, err := portOf(rc.Data)
	if err != nil {
		return nil, err
	}
	if rc.Repo == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "apk: the fill has no repository")
	}
	es, err := st.RemoteFileEntries(ctx, nil, rc.Repo.NumericID(), ap.dir, in.info.Name, in.info.Version)
	if err != nil {
		return nil, err
	}
	for _, e := range es {
		if bytes.Equal(e.Identity, in.info.Hash) {
			return &formats.Inspection{Package: in.info.Name, Version: in.info.Version, Properties: properties(fetchedAt(ap, in.info), in.info), Payload: in}, nil
		}
	}
	return nil, identityMismatch(p.Path, "has the identity "+in.info.Checksum()+", which no index of its directory names for it", nil)
}

// identityMismatch is the 502 of a fetched package the remote does not store (R-APK-015).
func identityMismatch(path, why string, cause error) error {
	opts := []errs.Option{}
	if cause != nil {
		opts = append(opts, errs.WithCause(cause))
	}
	return errs.E(errs.UpstreamFailed, errs.CodeAPKIdentityMismatch, "The upstream's file "+path+" "+why+"; it is not stored.", opts...)
}

// commitFill records a package file a remote stored (R-APK-015): it creates the version, or joins it when another directory holds the
// same name and version (Q-APK-26), sets the file's properties and records its row. The name's package row lock is taken first, as an
// upload's commit does.
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	ap, ok := parsePath(c.Path.Path)
	if !ok || ap.kind != kindPackage {
		return nil
	}
	in, _ := inspection(c)
	if in == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "apk: the fill of "+c.Path.Path+" was not inspected")
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	name, v := in.info.Name, in.info.Version
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	if err := f.joinVersion(ctx, c, pkg, live, v); err != nil {
		return err
	}
	at := fetchedAt(ap, in.info)
	if err := c.Packages.SetProperties(ctx, c.Item, properties(at, in.info)); err != nil {
		return err
	}
	return st.PutPackage(ctx, tx, in.row(c, at))
}

// inspection is the package InspectFill read for the commit.
func inspection(c formats.CommitEvent) (*incoming, bool) {
	if c.Inspection == nil {
		return nil, false
	}
	in, ok := c.Inspection.Payload.(*incoming)
	return in, ok
}
