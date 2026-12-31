package apk

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The check and the record of a package file a remote fetched (R-APK-015, Q-APK-36): InspectFill reads the file as an upload is read and
// holds its identity to the rows of its directory's stored indexes before anything is stored; the commit gives it its version, its
// properties and its row in apk_packages, as an upload's, without a claim and without marking the directory, whose indexes are the
// upstream's. A package an upload would refuse for its entry is stored and served as well, marked, and its row holds what names the file
// (Q-APK-16631).

// propUnread marks a remote's package file an upload would refuse, with the upload's code (formats.PropertyUnread).
const propUnread = "apk." + formats.PropertyUnread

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
// package's SHA-1, H-4025). Its architecture is not held to the directory, whose name an upstream chooses (Q-APK-51). What the reading
// holds is charged to the fetch: the commit reads the package, so the charge is given back when the fetch ends, at once only where the
// package is refused (Q-APK-45340).
func (a remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (_ *formats.Inspection, err error) {
	ap, ok := parsePath(p.Path)
	if !ok || ap.kind != kindPackage {
		return nil, nil //nolint:nilnil // no package: nothing to inspect
	}
	rd, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rd.Close() }()
	work := workmem.NewMeter(ctx, workStep)
	defer func() {
		if err != nil {
			work.Release()
		}
	}()
	in, err := readTimed(ctx, rd, a.f.Descriptor().Limits, work.Add)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if e, ok := errs.As(err); ok && (e.Kind == errs.Internal || e.Kind == errs.Unavailable) {
			return nil, err
		}
		return nil, identityMismatch(p.Path, "is no apk package Quader reads"+detailOf(err), err)
	}
	if err := in.checkName(ap); err != nil {
		return nil, identityMismatch(p.Path, "is not the package its file name names", err)
	}
	at, err := fetchedAt(ctx, rc, ap, in, p.Path)
	if err != nil {
		return nil, err
	}
	if in, err = in.recorded(at, sp.Size()); err != nil {
		return nil, err
	}
	in.at = at
	return &formats.Inspection{Package: in.info.Name, Version: in.info.Version, Properties: in.fetched(at), Payload: in}, nil
}

// fetchedAt refuses a fetched package whose identity no row of its directory's stored indexes names for its name and version, a row
// counting only where the keys in force verified its index (R-APK-016), and answers the path the remote records it under (Q-APK-51). A stored file read a second time was held to them when it was fetched and keeps the
// architecture of its row: its directory lists the package's newest version alone, so the indexes may name it no more.
func fetchedAt(ctx context.Context, rc formats.RemoteContext, ap apkPath, in *incoming, path string) (apkPath, error) {
	st, err := portOf(rc.Data)
	if err != nil {
		return apkPath{}, err
	}
	if rc.Repo == nil {
		return apkPath{}, errs.E(errs.Internal, errs.CodeInternal, "apk: the fill has no repository")
	}
	if rc.Reread {
		row, found, err := st.Package(ctx, nil, rc.Repo.NumericID(), ap.path())
		if err != nil {
			return apkPath{}, err
		}
		if found {
			ap.arch = row.Arch
			return ap, nil
		}
		return recordedAt(ap, in.info, false), nil
	}
	keys, err := keysOf(rc.Settings)
	if err != nil {
		return apkPath{}, err
	}
	es, err := st.RemoteFileEntries(ctx, nil, rc.Repo.NumericID(), keys.sum, ap.dir, in.info.Name, in.info.Version)
	if err != nil {
		return apkPath{}, err
	}
	if len(es) == 0 {
		return apkPath{}, unlisted(path)
	}
	listed := slices.ContainsFunc(es, func(e rows.RemoteEntry) bool { return bytes.Equal(e.Identity, in.info.Hash) })
	if !listed {
		return apkPath{}, identityMismatch(path, "has the identity "+in.info.Checksum()+", which no index of its directory names for it", nil)
	}
	return recordedAt(ap, in.info, isFeed(es)), nil
}

// unlisted is the 503 of a package no index names any more once it is fetched, though the gate found it in one (BeforeArtifact): the keys or
// the upstream's index changed meanwhile, which says nothing about the file, so no refusal of it is remembered and the next request reads
// the indexes again.
func unlisted(path string) error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "The indexes this remote checks its packages with changed while "+path+
		" was fetched, so it was not stored; try again.", errs.WithRetryAfter(time.Second))
}

// isFeed reports whether a directory is a feed as OpenWrt's are: the index that names the package is none of the two an architecture
// directory has (R-APK-006).
func isFeed(es []rows.RemoteEntry) bool {
	return !slices.ContainsFunc(es, func(e rows.RemoteEntry) bool {
		return strings.HasSuffix(e.IndexPath, "/"+IndexV2) || strings.HasSuffix(e.IndexPath, "/"+IndexV3)
	})
}

// recordedAt is the path a remote records a fetched package under (Q-APK-51): ap, whose last directory is the architecture of the row and
// of `apk.arch` when the package is built for it, or for noarch in an architecture directory (Alpine's tree); otherwise the package's own
// architecture, noarch included: an OpenWrt feed such as `base`, a target's `packages` or a kernel's `kmods/<version>` names none.
// apk_packages holds a row's architecture to the package's.
func recordedAt(ap apkPath, i apkfile.Info, feed bool) apkPath {
	if i.Arch != ap.arch && (i.Arch != noarch || feed) {
		ap.arch = i.Arch
	}
	return ap
}

// recorded is what the remote records of the package, a file of size bytes fetched to at: all of it, or what names the file, marked,
// when an upload would refuse its entry (Q-APK-16631).
func (in *incoming) recorded(at apkPath, size int64) (*incoming, error) {
	_, err := in.entry(at.arch, size)
	if err == nil {
		return in, nil
	}
	code, refused := untrusted.UnreadCode(err)
	if !refused {
		return nil, err
	}
	return in.named(code), nil
}

// fetched are the properties of the package a remote stored at at: an upload's, and the mark of one an upload would refuse.
func (in *incoming) fetched(at apkPath) map[string]string {
	p := properties(at, in.info)
	if in.unread != "" {
		p[propUnread] = in.unread
	}
	return p
}

// detailOf is the reader's sentence on a package it refused, as the end of another sentence.
func detailOf(err error) string {
	e, ok := errs.As(err)
	if !ok || e.Detail == "" {
		return ""
	}
	return " (" + strings.TrimSuffix(e.Detail, ".") + ")"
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
// same name and version (Q-APK-26), sets the file's properties and records its row and its scripts
// (R-APK-11560). The name's package row lock is taken first, as an upload's commit does.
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
	if err := c.Packages.SetProperties(ctx, c.Item, in.fetched(in.at)); err != nil {
		return err
	}
	if err := st.PutPackage(ctx, tx, in.row(c, in.at)); err != nil {
		return err
	}
	return c.Packages.SetScripts(ctx, c.Item, in.scriptsRead, in.scripts)
}

// inspection is the package InspectFill read for the commit.
func inspection(c formats.CommitEvent) (*incoming, bool) {
	if c.Inspection == nil {
		return nil, false
	}
	in, ok := c.Inspection.Payload.(*incoming)
	return in, ok
}
