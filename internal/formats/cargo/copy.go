package cargo

import (
	"bytes"
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
)

var _ formats.ItemsCopier = (*Format)(nil)

// OnItemsCopied implements formats.ItemsCopier (R-CARGO-013, storage.md R-STOR-019): a crate version copied into a local Cargo repository
// is a publish of the same line, in the copy's transaction. The platform has linked the .crate to the source's blob at its own path; the
// copier reads no byte of it and decides what a publish decides:
//
//   - under the crate's lock: the spelling the target holds (R-CARGO-004) and the version once by its cksum (R-CARGO-011), the same
//     cksum being the same copy again and a tombstone taking back its own .crate only;
//   - the crate's ownership and, for its first version, the auto claim, as the caller of the copy (storage.md Q-STOR-762);
//   - the version with the .crate as its lead and the rows of its dependencies (R-API-086), the source's row with its line, cksum and
//     yank, and package.published with the source repository.
//
// The bytes and the line do not change, so every Cargo.lock that pinned the version holds in the target too. A move leaves the source
// the version's tombstone (OnItemsRemoved, reason move).
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	lead := copiedCrate(e)
	if lead == nil {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" brought no .crate; it is not copied.")
	}
	canonical, versionCanon := e.TargetPackage, semver.Canon(e.TargetVersion)
	src, found, err := st.Version(ctx, tx, e.Source.ID, e.Package, semver.Canon(e.Version))
	if err != nil {
		return err
	}
	if !found || src.State != rows.StateLive {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" is not described in the source; it is not copied.")
	}
	if !bytes.Equal(lead.SHA256, src.Cksum[:]) {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+"'s .crate is not the file its line names; it is not copied.")
	}
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, canonical, src.Name)
	if err != nil {
		return err
	}
	repeat, err := admissible(ctx, st, tx, e.Target.ID, src.Name, canonical, versionCanon, src.Cksum)
	switch {
	case err != nil:
		return err
	case repeat:
		// The target holds the version with the same .crate: the same copy again changes nothing.
		return nil
	}
	return storeCopied(ctx, tx, st, e, pkg, src, lead)
}

// storeCopied writes the target's rows of a new version, as OnCommit writes those of a publish.
func storeCopied(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, pkg formats.PackageRef, src rows.Version, lead *formats.CopiedItem) error {
	canonical := e.TargetPackage
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if semver.Canon(v.Version) == src.VersionCanon {
			return versionExists(src.Name, v.Version)
		}
	}
	first := len(live) == 0
	target := formats.Target{Package: canonical, Version: src.Version, Path: lead.Target.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := e.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	claim := ""
	if first {
		res, err := e.Packages.AutoClaim(ctx, canonical)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	id, err := e.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: src.Version, DisplayVersion: src.Version, LeadItem: &lead.Target, Attributes: e.SourceVersion.Attributes, CreatedBy: e.Actor,
	})
	if err != nil {
		return err
	}
	if err := st.PutVersionFacts(ctx, tx, int64(id), src.Line); err != nil {
		return err
	}
	found, err := st.CopyVersion(ctx, tx, e.Source.ID, e.Target.ID, canonical, src.VersionCanon)
	if err != nil {
		return err
	}
	if !found {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" is not described in the source; it is not copied.")
	}
	return st.RecordPublished(ctx, tx, rows.Published{
		RepoKey: e.Target.Name.String(), Canonical: canonical, Name: src.Name, Version: src.Version, Path: lead.Target.Path,
		SHA256: src.Cksum, Size: lead.Size, Actor: e.Actor, Claim: claim, CopiedFrom: e.Source.Name.String(),
	})
}

// copiedCrate picks a unit's .crate, the copy of the source version's lead.
func copiedCrate(e formats.CopyEvent) *formats.CopiedItem {
	for i, it := range e.Items {
		if _, _, ok := names.ParseCratePath(it.Target.Path); ok && it.Source.ID == e.SourceVersion.LeadItem {
			return &e.Items[i]
		}
	}
	return nil
}
