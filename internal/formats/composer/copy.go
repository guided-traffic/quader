package composer

import (
	"bytes"
	"context"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/minify"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

var (
	_ formats.ItemsCopier   = (*Format)(nil)
	_ formats.VersionCopier = (*Format)(nil)
)

// VersionClosure implements formats.VersionCopier (R-COMPOSER-013): a version is its one archive, copied to <name>/<version>.zip of the
// target, a local's address. A local's archive is at that path already; a remote's is the archive its row's entry names below dist/, and
// a copy of it promotes what the remote fetched into a local. A remote's dev version is refused, as a local holds tagged versions only
// (Q-COMPOSER-13), and so is a tar archive, as a local's archive is a zip (R-COMPOSER-006). A version the source holds no live row of is
// 404.
func (f *Format) VersionClosure(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, v formats.CopyVersion) ([]formats.ClosureItem, error) {
	target := archivePath(v.TargetPackage, v.TargetVersion)
	if repo.Class != formats.Remote {
		return []formats.ClosureItem{{Source: archivePath(v.Package, v.Version), Target: target}}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	normalized, err := semver.Normalize(v.Version)
	if err != nil {
		return nil, notFound("version " + v.Version + " of " + v.Package)
	}
	row, found, err := st.Version(ctx, nil, repo.ID, v.Package, normalized)
	if err != nil {
		return nil, err
	}
	if !found || row.State != rows.StateLive {
		return nil, notFound("version " + v.Version + " of " + v.Package)
	}
	e, ok := heldEntry(&row, semver.ParseStability(row.Version) == semver.Dev, f.limits())
	if !ok {
		return nil, errs.E(errs.Conflict, errs.CodeConflict, v.Package+" "+v.Version+" is not described in the source; it is not copied.")
	}
	item := formats.ClosureItem{Source: e.path(), Target: target}
	switch {
	case e.dev:
		item.Refusal = errs.E(errs.Unprocessable, errs.CodeInvalidVersion,
			v.Package+" "+v.Version+" is a dev version, which a local Composer repository does not hold; it is not copied.")
	case e.typ != distZip:
		item.Refusal = errs.E(errs.Unprocessable, errs.CodeCopyNotSupported,
			v.Package+" "+v.Version+"'s archive is a "+e.typ+", and a local Composer repository holds zip archives; it is not copied.")
	}
	return []formats.ClosureItem{item}, nil
}

// OnItemsCopied implements formats.ItemsCopier (R-COMPOSER-013, storage.md R-STOR-019): a version copied into a local Composer repository
// is stored there as an upload of the same archive stores it, in the copy's transaction. The platform has linked the archive to the
// source's blob at its own path, <name>/<version>.zip; the copier reads no byte of it and decides what an upload decides:
//
//   - under the package's lock: the version once by its normalized version and the archive's SHA-256 (R-COMPOSER-011), the same archive
//     at the same version being the same copy again; a version in the target's trash and a tombstone refuse it, as they refuse an upload;
//     the bound of a package's versions;
//   - the package's ownership and, for its first version, the auto claim, as the caller of the copy (storage.md Q-STOR-762);
//   - the version with the archive as its lead, the source's row with its entry, its digests and its dates (Q-COMPOSER-35), the PHP and
//     the packages the entry requires (R-COMPOSER-026), and package.published with the source repository.
//
// The bytes and the entry do not change, so the target's dist names its own address with the same SHA-1 as reference and shasum, and
// every composer.lock that pinned the version holds against the target too. A remote's stored version (VersionClosure) keeps its entry
// but for the members a local writes itself: its dist names the local's address with the archive's SHA-1; an entry past the upload's bound
// (R-COMPOSER-010) is not copied. A move leaves the source the version's tombstone (OnItemsRemoved, reason move).
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	lead := copiedArchive(e)
	if lead == nil {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" brought no archive; it is not copied.")
	}
	name, v := e.TargetPackage, e.TargetVersion
	undescribed := errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" is not described in the source; it is not copied.")
	normalized, err := semver.Normalize(v)
	if err != nil {
		return undescribed
	}
	srcNormalized, err := semver.Normalize(e.Version)
	if err != nil {
		return undescribed
	}
	src, found, err := st.Version(ctx, tx, e.Source.ID, e.Package, srcNormalized)
	if err != nil {
		return err
	}
	if !found || src.State != rows.StateLive || src.Version != e.Version {
		return undescribed
	}
	if !bytes.Equal(lead.SHA256, src.SHA256[:]) {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+"'s archive is not the one its entry names; it is not copied.")
	}
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, name, name)
	if err != nil {
		return err
	}
	repeat, held, err := admitVersion(ctx, st, tx, e.Target.ID, name, normalized, src.SHA256)
	switch {
	case err != nil:
		return err
	case repeat && held.Version == v:
		// The target holds the version with the same archive: the same copy again changes nothing.
		return nil
	case repeat:
		// The same archive under another spelling of the version (1.2.0 and v1.2.0): the copy would store it a second time.
		return versionExists(name, held.Version)
	}
	return f.storeCopied(ctx, tx, st, e, pkg, src, lead)
}

// storeCopied writes the target's rows of a new version, as OnCommit writes those of an upload.
func (f *Format) storeCopied(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, pkg formats.PackageRef, src rows.Version, lead *formats.CopiedItem) error {
	name := e.TargetPackage
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if n, err := semver.Normalize(v.Version); err == nil && n == src.Normalized {
			return versionExists(name, v.Version)
		}
	}
	if len(live) >= MaxVersions {
		return tooManyVersions(name)
	}
	first := len(live) == 0
	target := formats.Target{Package: name, Version: src.Version, Path: lead.Target.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := e.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	claim := ""
	if first {
		res, err := e.Packages.AutoClaim(ctx, name)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	var entry []byte
	if e.Source.Class == formats.Remote {
		if entry, err = promotedEntry(src.Entry, f.limits()); err != nil {
			return err
		}
		if len(entry) > maxEntryBytes-entryRoom+timeRoom {
			return errs.E(errs.Unprocessable, errs.CodeComposerInvalidArchive, e.Package+" "+e.Version+" is not copied: its entry in the package's "+
				"document would not stay "+strconv.Itoa(entryRoom>>10)+" KiB below "+strconv.Itoa(maxEntryBytes>>20)+" MiB.")
		}
	}
	kept := src.Entry
	if entry != nil {
		kept = entry
	}
	id, err := e.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: src.Version, DisplayVersion: src.Version, LeadItem: &lead.Target, Attributes: versionAttributes(kept), CreatedBy: e.Actor,
	})
	if err != nil {
		return err
	}
	if err := st.PutVersionFacts(ctx, tx, int64(id), kept); err != nil {
		return err
	}
	found, err := st.CopyVersion(ctx, tx, e.Source.ID, e.Target.ID, name, src.Normalized, entry)
	if err != nil {
		return err
	}
	if !found {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" is not described in the source; it is not copied.")
	}
	return st.RecordPublished(ctx, tx, rows.Published{
		RepoKey: e.Target.Name.String(), Name: name, Version: src.Version, Path: lead.Target.Path, SHA256: src.SHA256, Size: lead.Size,
		Actor: e.Actor, Claim: claim, CopiedFrom: e.Source.Name.String(),
	})
}

// timeRoom is what a document adds to an entry without a time (entryOf). The entry of a remote in front of another Quader has the time that
// one added, so a copy may be longer by it than an upload: the longest entry an upload admits is copied.
const timeRoom = len(`,"time":"2006-01-02T15:04:05+00:00"`)

// copiedArchive picks a unit's archive, the copy of the source version's lead.
func copiedArchive(e formats.CopyEvent) *formats.CopiedItem {
	for i, it := range e.Items {
		if name, v, ok := parseArchivePath(it.Target.Path); ok && name == e.TargetPackage && v == e.TargetVersion &&
			it.Source.ID == e.SourceVersion.LeadItem {
			return &e.Items[i]
		}
	}
	return nil
}

// promotedEntry is a remote's entry as a local keeps it (R-COMPOSER-013, Q-COMPOSER-15): the members a local's entry writes itself go
// (name, version, version_normalized, published-time, abandoned, dist), and so do source and notification-url, which no entry of Quader
// carries; every other member stays as the upstream wrote it, time included.
func promotedEntry(raw []byte, lim untrusted.Limits) ([]byte, error) {
	e, err := minify.ParseEntry(raw, lim)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The stored entry of a remote's version does not read.", errs.WithCause(err))
	}
	out := make(minify.Entry, 0, len(e))
	for _, m := range e {
		switch m.Key {
		case memberName, memberVersion, "version_normalized", "published-time", "abandoned", memberDist, memberSource, memberNotificationURL:
			continue
		}
		out = append(out, m)
	}
	return out.AppendJSON(nil), nil
}
