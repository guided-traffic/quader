package pub

import (
	"bytes"
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/archive"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubspec"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

var _ formats.ItemsCopier = (*Format)(nil)

// OnItemsCopied implements formats.ItemsCopier (R-PUB-013, storage.md R-STOR-019): a version copied into a local pub repository is stored
// there as a publish of the same archive stores it, in the copy's transaction. A version is its one archive at
// packages/<name>/versions/<version>.tar.gz, a local's and a remote's alike, so the platform has linked it to the source's blob at that
// path; the copier reads no byte of it and decides what a publish decides (publish.go, hooks.go):
//
//   - under the package's lock: the name's spelling and the version once by pub's equality and the archive's SHA-256 (R-PUB-003,
//     R-PUB-010), the same archive at the same version being the same copy again; a version in the target's trash, other bytes and a
//     tombstone of other bytes younger than 90 days refuse it, as they refuse a publish;
//   - the package's ownership and, for its first version, the auto claim, as the caller of the copy (storage.md Q-STOR-762);
//   - the version with the archive as its lead and the source's attributes (the search's description and topics), the dependencies of
//     its pubspec (R-API-086), the source's row with its pubspec, the texts kept of the archive, its retraction and its publish time,
//     and package.published with the source repository. The archive keeps the properties the platform copied with it, the
//     format's own of the same bytes (pub.unchecked of a remote's archive included).
//
// The bytes do not change, so the target's listing names the same archive_sha256 and every pubspec.lock that pinned the version holds
// against the target too. A package's discontinuation is the package's, not the version's: the copy carries none. A move leaves the
// source the version's tombstone (OnItemsRemoved, reason move).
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
	src, err := copiedRow(ctx, st, tx, e)
	if err != nil {
		return err
	}
	if !bytes.Equal(lead.SHA256, src.SHA256[:]) {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+"'s archive is not the one its listing names; it is not copied.")
	}
	v, err := pubver.Parse(src.Version)
	if err != nil {
		return undescribed(e)
	}
	name := e.TargetPackage
	in := &incoming{
		a: archive.Archive{
			Pubspec: pubspec.Pubspec{Name: name, Version: src.Version, SDK: src.SDK, Flutter: src.Flutter, JSON: src.Pubspec}, SHA256: src.SHA256,
		},
		v:    v,
		fold: names.Fold(name),
		path: lead.Target.Path,
	}
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, name, name)
	if err != nil {
		return err
	}
	if held, err := st.LockPackage(ctx, tx, e.Target.ID, in.fold, name); err != nil {
		return err
	} else if held != name {
		return nameTaken(name, held, e.Target.Name)
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	if repeat, err := admissible(ctx, st, tx, e.Target, in, live, time.Now()); err != nil || repeat {
		// The target holds the version with the same archive: the same copy again changes nothing.
		return err
	}
	return storeCopied(ctx, tx, st, e, pkg, in, lead, len(live) == 0)
}

// storeCopied writes the target's rows of a new version, as OnCommit writes those of a publish.
func storeCopied(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, pkg formats.PackageRef, in *incoming, lead *formats.CopiedItem, first bool) error {
	name := in.name()
	if first {
		if err := expireDiscontinuation(ctx, st, tx, e.Target, in.fold, time.Now()); err != nil {
			return err
		}
	}
	target := formats.Target{Package: name, Version: in.version(), Path: lead.Target.Path, Actions: []formats.Action{formats.ActionDeploy}}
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
	id, err := e.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: in.version(), DisplayVersion: in.version(), LeadItem: &lead.Target, Attributes: e.SourceVersion.Attributes, CreatedBy: e.Actor,
	})
	if err != nil {
		return err
	}
	if err := st.PutVersionFacts(ctx, tx, int64(id), in.a.Pubspec.JSON); err != nil {
		return err
	}
	if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
		return err
	}
	found, err := st.CopyVersion(ctx, tx, rows.CopiedVersion{FromRepoID: e.Source.ID, ToRepoID: e.Target.ID, Fold: in.fold, Canonical: in.v.Canonical()})
	if err != nil {
		return err
	}
	if !found {
		return undescribed(e)
	}
	return st.RecordPublished(ctx, tx, rows.Published{
		RepoKey: e.Target.Name.String(), Name: name, Version: in.version(), Path: lead.Target.Path, SHA256: in.a.SHA256, Size: lead.Size,
		Actor: e.Actor, Claim: claim, CopiedFrom: e.Source.Name.String(),
	})
}

// copiedRow reads the source's live row of the copied version: the package in the spelling the source holds, the version as recorded there.
func copiedRow(ctx context.Context, st Store, tx formats.Tx, e formats.CopyEvent) (rows.Version, error) {
	v, err := pubver.Parse(e.Version)
	if err != nil || names.Valid(e.Package) != nil {
		return rows.Version{}, undescribed(e)
	}
	fold := names.Fold(e.Package)
	p, found, err := st.Package(ctx, tx, e.Source.ID, fold)
	if err != nil {
		return rows.Version{}, err
	}
	if !found || p.Name != e.Package {
		return rows.Version{}, undescribed(e)
	}
	vs, err := st.Versions(ctx, tx, e.Source.ID, fold)
	if err != nil {
		return rows.Version{}, err
	}
	for _, r := range vs {
		if r.Canonical == v.Canonical() && r.State == rows.StateLive && r.Version == e.Version {
			return r, nil
		}
	}
	return rows.Version{}, undescribed(e)
}

// undescribed refuses a copied version the source keeps no live row of.
func undescribed(e formats.CopyEvent) error {
	return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" is not described in the source; it is not copied.")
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
