package gomod

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
)

var _ formats.ItemsCopier = (*Format)(nil)

// The notes of an upstream's version the target holds without a verified record: the source has none (Q-GO-16940), or it has one that
// the caller, who is no owner of the module in the target, may not bring (Q-GO-23372).
const (
	noteCopiedUnverified         = "go_copied_unverified"
	noteCopiedUnverifiedNotOwner = "go_copied_unverified_not_owner"
)

// OnItemsCopied implements formats.ItemsCopier (R-GO-009, storage.md R-STOR-019, Q-GO-40): a module version copied into a local Go
// repository is stored there as a publish of the same files stores it, in the copy's transaction. The platform has linked the zip and
// the .mod to the source's blobs at their own paths; the copier writes the target's rows and decides what a publish decides:
//
//   - under the module's lock and the lock of its path's fold: the version once by its two h1: hashes (R-GO-007), the same hashes being
//     the same version again and a tombstone taking back its own files only, and a path that differs from a held module's only by case
//     (Q-GO-2), by the publish's own check; a .zip or .mod that replaced a held one of the same h1: hash is refused, since a publish of
//     the version again keeps the stored files (storage.md Q-STOR-862);
//   - the module's ownership and, for its first version, the auto claim, as the caller of the copy (storage.md Q-STOR-762);
//   - the version with the zip as its lead and the .mod linked to it, the row of gomod_versions copied from the source's (both h1:
//     hashes, the facts, the README), and package.published with the source repository.
//
// The bytes do not change, so every go.sum line a consumer holds for the version names the target's files too. The .info names the time
// the target took the version, as a publish's does (R-GO-008); the target, a local repository, relays no checksum database, and keeps the
// source's verified record of one where it is of the version's own hashes (Q-GO-23371), so that a virtual's relay still sends a lookup of
// the public module (Q-GO-42); a toolchain's version is copied with such a record only (Q-GO-3600). Any other version of an upstream's
// that arrives without one is taken with a note (noteUnverified), and the same copy again, by who may change the module, brings the record
// the source has gained since (bringRecord). A remote's version whose .mod or .zip its cache lacks is refused (go_not_cached). A move
// leaves the source the version's tombstone (OnItemsRemoved, reason move).
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	module, ver := e.TargetPackage, e.TargetVersion
	zip, mod := copiedFiles(e)
	if zip == nil || mod == nil {
		missing := ".zip"
		if mod == nil {
			missing = ".mod"
		}
		return errs.E(errs.Conflict, errs.CodeGoNotCached,
			"The source has not cached the "+missing+" of "+module+" "+ver+"; a version is copied with its .zip and its .mod: download it through the remote first.")
	}
	// The package row lock first and the lock of the fold after it, in every hook: no two transactions wait on each other in a circle.
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, module, module)
	if err != nil {
		return err
	}
	if err := st.LockFolded(ctx, tx, e.Target.ID, modpath.Fold(module)); err != nil {
		return err
	}
	src, found, err := st.Version(ctx, tx, e.Source.ID, e.Package, e.Version)
	if err != nil {
		return err
	}
	if !found || src.State != rows.StateLive {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" is not described in the source; it is not copied.")
	}
	repeat, err := admissible(ctx, st, tx, e.Target.ID, module, ver, src.ZipHash, src.ModHash)
	switch {
	case err != nil:
		return err
	case repeat && (zip.Replaced != nil || mod.Replaced != nil):
		// The h1: hash names the files in a zip, not the zip's bytes: an overwrite may bring another zip of the same files.
		return versionExists(module, ver)
	case repeat:
		// The target holds the version with the same h1: hashes: the same copy again changes nothing but its record.
		kept, err := bringRecord(ctx, tx, st, e, src, zip.Target.Path)
		if err != nil {
			return err
		}
		return noteUnverified(ctx, tx, st, e, src, kept)
	}
	if err := toolchainProven(ctx, tx, st, e, src); err != nil {
		return err
	}
	if err := storeCopied(ctx, tx, st, e, pkg, src, zip, mod); err != nil {
		return err
	}
	return noteUnverified(ctx, tx, st, e, src, false)
}

// bringRecord brings the source's record of a version the target holds, where it proves the version and is not the target's already
// (Q-GO-16941). What a module's version says of itself is its owners' to change, so the caller is asked as for a change that publishes
// nothing: refused is true for one who may not make it, and the target keeps what it holds (Q-GO-23372).
func bringRecord(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, src rows.Version, path string) (refused bool, err error) {
	r, found, err := st.SumRecord(ctx, tx, e.Source.ID, e.Package, e.Version)
	if err != nil || !found || !proves(r, src) {
		return false, err
	}
	held, found, err := st.SumRecord(ctx, tx, e.Target.ID, e.TargetPackage, e.TargetVersion)
	if err != nil || found && proves(held, src) && held.Database == r.Database {
		return false, err
	}
	target := formats.Target{Package: e.TargetPackage, Version: e.TargetVersion, Path: path, Actions: []formats.Action{formats.ActionDeploy}}
	err = e.Packages.Claim(ctx, target, formats.OwnershipWrite{})
	if refusal, ok := errs.As(err); ok && refusal.Code == errs.CodePackageOwnedByOtherOwner {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, st.CopySumRecord(ctx, tx, e.Source.ID, e.Target.ID, e.TargetPackage, e.TargetVersion)
}

// noteUnverified says of an upstream's version (one of a remote, or one with the upstream mark) that the target now holds it without a
// verified record of its own two hashes, what a virtual repository's relay makes of that (virtualPrivate), and what changes it
// (Q-GO-16940): a verification through a remote, or, where the source has one the caller may not bring (kept), who may, by a code of its own. A version its own
// team published, which no checksum database holds, is copied without a word.
func noteUnverified(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, src rows.Version, kept bool) error {
	if e.Source.Class != formats.Remote && !e.SourceVersion.Upstream {
		return nil
	}
	held, found, err := st.SumRecord(ctx, tx, e.Target.ID, e.TargetPackage, e.TargetVersion)
	if err != nil || found && proves(held, src) {
		return err
	}
	code, target, source := noteCopiedUnverified, e.Target.Name.String(), e.Source.Name.String()
	remedy := "download the version with the go command through " + source + ", with a checksum database set there that holds the module, and copy it again."
	switch {
	case kept:
		code = noteCopiedUnverifiedNotOwner
		remedy = "an owner of the module in " + target + ", or who manages " + target + ", copies the version again from " + source + "."
	case e.Source.Class != formats.Remote:
		remedy = "download the version with the go command through a remote repository with a checksum database that holds the module, and copy it from there."
	}
	e.Say(formats.CopyNote{Code: code, Text: "No checksum database has verified " + e.TargetPackage + " " + e.TargetVersion +
		": virtual repositories that contain " + target + " answer checksum lookups of the module as for a private module (GONOSUMDB)." +
		" To change that, " + remedy})
	return nil
}

// proves reports whether r is a verified record of a checksum database with the version's own two hashes.
func proves(r rows.SumRecord, v rows.Version) bool {
	return r.State == rows.SumVerified && r.ZipHash == v.ZipHash && r.ModHash == v.ModHash
}

// toolchainProven refuses the copy of a version of modpath.Toolchain whose source holds no verified record of a checksum database with
// the version's own two hashes (Q-GO-3600): the go command takes a toolchain no other way. Any other module passes.
func toolchainProven(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, src rows.Version) error {
	if e.Package != modpath.Toolchain {
		return nil
	}
	r, found, err := st.SumRecord(ctx, tx, e.Source.ID, e.Package, e.Version)
	if err != nil {
		return err
	}
	if !found || !proves(r, src) {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+
			" is copied only as a remote has checked it against the checksum database: download it through a remote that checks one first.")
	}
	return nil
}

// storeCopied writes the target's rows of a new version, as commitZip writes those of a publish.
func storeCopied(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, pkg formats.PackageRef, src rows.Version, zip, mod *formats.CopiedItem) error {
	module, ver := e.TargetPackage, e.TargetVersion
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.Version == ver {
			return versionExists(module, ver)
		}
	}
	first := len(live) == 0
	target := formats.Target{Package: module, Version: ver, Path: zip.Target.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := e.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	claim := ""
	if first {
		res, err := e.Packages.AutoClaim(ctx, module)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	facts := e.SourceVersion.Attributes
	id, err := e.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: ver, DisplayVersion: ver, LeadItem: &zip.Target, Attributes: facts, CreatedBy: e.Actor,
	})
	if err != nil {
		return err
	}
	if err := e.Packages.LinkItem(ctx, mod.Target, id, false); err != nil {
		return err
	}
	// The modules the version requires are who it depends on (R-GO-020, R-API-086).
	if err := st.PutVersionFacts(ctx, tx, int64(id), facts); err != nil {
		return err
	}
	found, err := st.CopyVersion(ctx, tx, e.Source.ID, e.Target.ID, e.Package, e.Version)
	if err != nil {
		return err
	}
	if !found {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" is not described in the source; it is not copied.")
	}
	return st.RecordPublished(ctx, tx, rows.Published{
		RepoKey: e.Target.Name.String(), Module: module, Version: ver, Path: zip.Target.Path, ModPath: mod.Target.Path,
		SHA256: sum32(zip.SHA256), Size: zip.Size, ModSHA256: sum32(mod.SHA256), ModSize: mod.Size, ZipHash: src.ZipHash, ModHash: src.ModHash, Actor: e.Actor, Claim: claim,
		CopiedFrom: e.Source.Name.String(),
	})
}

// copiedFiles picks a unit's zip and .mod of the version by their target paths.
func copiedFiles(e formats.CopyEvent) (zip, mod *formats.CopiedItem) {
	for i, it := range e.Items {
		c, ok := parse(it.Target.Path)
		if !ok || !c.canonical() || c.module != e.TargetPackage || c.version != e.TargetVersion {
			continue
		}
		switch c.kind {
		case kindZip:
			zip = &e.Items[i]
		case kindMod:
			mod = &e.Items[i]
		}
	}
	return zip, mod
}
