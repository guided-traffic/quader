package hex

import (
	"bytes"
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

var _ formats.ItemsCopier = (*Format)(nil)

// OnItemsCopied implements formats.ItemsCopier (R-HEX-014, storage.md R-STOR-019): a release copied into a local Hex repository is
// stored there as a publish of the same tarball stores it, in the copy's transaction. The platform has linked the tarball and the
// documentation to the source's blobs at their own paths; the copier reads no byte of them and decides what a publish decides:
//
//   - under the package's lock the version once (Q-HEX-12): the same tarball is the same copy again, other bytes and a version in the
//     target's trash are refused;
//   - the package's ownership and, for its first release, the auto claim, as the caller of the copy (storage.md Q-STOR-762);
//   - the version with the tarball as its lead, the source's row with its checksums, requirements, metadata, README and retirement, and
//     package.published with the source repository.
//
// The documentation joins the release, one the target held already included, as a publish of it does (R-HEX-013). The target renders and
// signs the release with its own key. A move leaves the source as a removal for good does (OnItemsRemoved, reason move).
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	lead, docs := copiedFiles(e)
	if lead == nil {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" brought no tarball; it is not copied.")
	}
	src, found, err := st.Release(ctx, tx, e.Source.ID, e.Package, e.Version)
	if err != nil {
		return err
	}
	if !found || !bytes.Equal(lead.SHA256, src.OuterChecksum[:]) {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" is not described in the source as its tarball; it is not copied.")
	}
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, e.TargetPackage, e.SourcePackage.DisplayName)
	if err != nil {
		return err
	}
	repeat, err := admit(ctx, st, tx, e.Target.ID, e.TargetPackage, e.TargetVersion, src.OuterChecksum)
	if err != nil {
		return err
	}
	if !repeat {
		if err := storeCopied(ctx, tx, st, e, pkg, lead); err != nil {
			return err
		}
	}
	if docs == nil || (repeat && docs.Unchanged) {
		return nil
	}
	return joinDocs(ctx, tx, st, e.Packages, pkg, docs.Target, e.TargetVersion)
}

// storeCopied writes the target's rows of a new release, as OnCommit writes those of a publish.
func storeCopied(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, pkg formats.PackageRef, lead *formats.CopiedItem) error {
	name, version := e.TargetPackage, e.TargetVersion
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first := len(live) == 0
	claim, err := claimRelease(ctx, e.Packages, name, version, first, first)
	if err != nil {
		return err
	}
	ver, err := e.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: version, DisplayVersion: e.SourceVersion.DisplayVersion, LeadItem: &lead.Target, Attributes: e.SourceVersion.Attributes,
		CreatedBy: e.Actor,
	})
	if err != nil {
		return err
	}
	found, err := st.CopyRelease(ctx, tx, e.Source.ID, e.Target.ID, name, version, lead.Target.ID)
	if err != nil {
		return err
	}
	if !found {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" is not described in the source; it is not copied.")
	}
	if err := st.PutDependencies(ctx, tx, int64(ver)); err != nil {
		return err
	}
	pub := rows.Published{
		RepoKey: e.Target.Name.String(), Name: name, Version: version, Path: lead.Target.Path, Size: lead.Size, Actor: e.Actor, Claim: claim,
		CopiedFrom: e.Source.Name.String(),
	}
	copy(pub.SHA256[:], lead.SHA256)
	return st.RecordPublished(ctx, tx, pub)
}

// copiedFiles picks a unit's tarball, the copy of the source version's lead, and its documentation.
func copiedFiles(e formats.CopyEvent) (lead, docs *formats.CopiedItem) {
	for i := range e.Items {
		it := &e.Items[i]
		switch l := parsePath(it.Target.Path); {
		case l.name != e.TargetPackage || l.version != e.TargetVersion:
		case l.kind == kindTarball && it.Source.ID == e.SourceVersion.LeadItem:
			lead = it
		case l.kind == kindDocs:
			docs = it
		}
	}
	return lead, docs
}
