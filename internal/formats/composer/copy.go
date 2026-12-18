package composer

import (
	"bytes"
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
)

var _ formats.ItemsCopier = (*Format)(nil)

// OnItemsCopied implements formats.ItemsCopier (R-COMPOSER-013, storage.md R-STOR-019): a version copied into a local Composer repository
// is stored there as an upload of the same archive stores it, in the copy's transaction. The platform has linked the archive to the
// source's blob at its own path, <name>/<version>.zip; the copier reads no byte of it and decides what an upload decides:
//
//   - under the package's lock: the version once by its normalized version and the archive's SHA-256 (R-COMPOSER-011), the same archive
//     at the same version being the same copy again; a version in the target's trash and a tombstone refuse it, as they refuse an upload;
//     the bound of a package's versions;
//   - the package's ownership and, for its first version, the auto claim, as the caller of the copy (storage.md Q-STOR-762);
//   - the version with the archive as its lead, the source's row with its entry, its digests and its dates (Q-COMPOSER-35), and
//     package.published with the source repository.
//
// The bytes and the entry do not change, so the target's dist names its own address with the same SHA-1 as reference and shasum, and
// every composer.lock that pinned the version holds against the target too. A move leaves the source the version's tombstone
// (OnItemsRemoved, reason move). A remote's stored version comes with the class remote (package COMPOSER-4).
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
	return storeCopied(ctx, tx, st, e, pkg, src, lead)
}

// storeCopied writes the target's rows of a new version, as OnCommit writes those of an upload.
func storeCopied(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, pkg formats.PackageRef, src rows.Version, lead *formats.CopiedItem) error {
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
	if _, err := e.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: src.Version, DisplayVersion: src.Version, LeadItem: &lead.Target, Attributes: e.SourceVersion.Attributes, CreatedBy: e.Actor,
	}); err != nil {
		return err
	}
	found, err := st.CopyVersion(ctx, tx, e.Source.ID, e.Target.ID, name, src.Normalized)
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
