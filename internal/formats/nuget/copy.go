package nuget

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

var _ formats.ItemsCopier = (*Format)(nil)

// OnItemsCopied implements formats.ItemsCopier (storage.md R-STOR-019, R-NUGET-005, R-NUGET-006): a version copied into a local NuGet
// repository is stored there as a push of the same .nupkg stores it, in the copy's transaction. The platform has linked the version's
// items to the source's blobs: the .nupkg, the .nuspec, the symbol package and the PDBs its indexing extracted. The copier writes the
// target's rows from the source's and decides what a push decides, whatever the request's overwrite says:
//
//   - the ID by the rule of a local repository (R-NUGET-003), which a remote's legacy ID may break, and the framework, the IDs and the
//     version ranges of every dependency group (checkDependencies), which a remote keeps as its upstream wrote them;
//   - a version the target holds with the same .nupkg is the same copy again: it gains the files it lacked (a symbol package with
//     its keys) and nothing else; one it holds with other bytes is refused (nuget_version_exists), and so is a symbol package of other
//     bytes (nuget_symbol_package_exists);
//   - a tombstoned number is refused (nuget_version_deleted), a reserved one admits only the bytes it was reserved for
//     (nuget_version_reserved), as for a push;
//   - the package ownership of R-AUTHZ-018 and, for the first version of the ID, the auto claim of R-REPO-023, as the caller of the
//     copy (Q-STOR-762).
//
// The version keeps its listing state, its metadata with a deprecation, and its symbol rows: a PDB the source serves by its key the
// target serves by the same key at once (Q-NUGET-187). A version without a .nuspec in the source (a remote's) gets it out of the copied
// .nupkg after the copy's commit, from the copy's request within its bound or from the job nuget-nuspec-extract (Q-NUGET-193). A move's
// tombstone in the source is the source's removal hook's (R-NUGET-006), which refuses a move back.
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	if e.Target.Class != formats.Local {
		return errs.E(errs.Unprocessable, errs.CodeCopyNotSupported, "A NuGet version is copied into a local repository.")
	}
	st, err := storeOf(e.Data)
	if err != nil {
		return err
	}
	lead, others := copiedLead(e)
	if lead == nil {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" has no package in the source; it is not copied.")
	}
	src, found, err := st.CopySource(ctx, tx, int64(e.SourceVersion.ID))
	if err != nil {
		return err
	}
	if !found {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" is not described in the source; it is not copied.")
	}
	if err := id.ValidateLocal(src.DeclaredID); err != nil {
		return err
	}
	if err := checkDependencies(asDeclared(src.DependencyGroups)); err != nil {
		return err
	}
	n := number{declaredID: src.DeclaredID, lowerID: e.TargetPackage, lowerVersion: e.TargetVersion}
	// The package row lock first, as a push takes it: the version and tombstone checks read after it (R-NUGET-006).
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, n.lowerID, n.declaredID)
	if err != nil {
		return err
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.Version == n.lowerVersion {
			return f.copyOntoStored(ctx, tx, st, e, pkg, v.ID, n, lead, others)
		}
	}
	reserved, err := f.tombstoneVerdict(ctx, tx, st, e.Target.ID, n, src.SHA512)
	if err != nil {
		return err
	}
	return f.storeCopied(ctx, tx, st, e, copiedVersion{n: n, pkg: pkg, first: len(live) == 0, reserved: reserved, lead: lead, others: others, sha512: src.SHA512})
}

// asDeclared are a source's dependency groups with their ranges as a .nuspec declares them: a registration, which a remote's row is read
// from, writes a dependency without a range as the interval without a bound.
func asDeclared(groups []rows.DependencyGroup) []rows.DependencyGroup {
	out := make([]rows.DependencyGroup, len(groups))
	for i, g := range groups {
		out[i] = rows.DependencyGroup{TargetFramework: g.TargetFramework, Dependencies: slices.Clone(g.Dependencies)}
		for j, d := range g.Dependencies {
			if everyVersion(d.Version) {
				out[i].Dependencies[j].Version = ""
			}
		}
	}
	return out
}

// copiedVersion is a version the copier stores in the target.
type copiedVersion struct {
	n        number
	pkg      formats.PackageRef
	first    bool
	reserved bool
	lead     *formats.CopiedItem
	others   []formats.CopiedItem
	sha512   []byte
}

// storeCopied writes the target's rows of a new version, as commitVersion writes those of a push.
func (f *Format) storeCopied(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, c copiedVersion) error {
	n := c.n
	if err := e.Packages.Claim(ctx, formats.Target{Package: n.lowerID, Version: n.lowerVersion, Path: NupkgPath(n.lowerID, n.lowerVersion), Actions: []formats.Action{formats.ActionDeploy}},
		formats.OwnershipWrite{Publish: true, FirstVersion: c.first}); err != nil {
		return err
	}
	claim := ""
	if c.first {
		res, err := e.Packages.AutoClaim(ctx, n.lowerID)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	vid, err := e.Packages.InsertVersion(ctx, c.pkg, formats.NewVersion{
		Version: n.lowerVersion, DisplayVersion: e.SourceVersion.DisplayVersion, LeadItem: &c.lead.Target, CreatedBy: e.Actor,
	})
	if err != nil {
		return err
	}
	linked := map[int64]int64{}
	for _, it := range c.others {
		if err := e.Packages.LinkItem(ctx, it.Target, vid, false); err != nil {
			return err
		}
		linked[it.Source.ID] = it.Target.ID
	}
	_, at, err := e.Packages.BumpRevision(ctx, c.pkg)
	if err != nil {
		return err
	}
	if err := e.Packages.SetProperties(ctx, c.lead.Target, map[string]string{"nuget.id": n.lowerID, "nuget.version": n.lowerVersion}); err != nil {
		return err
	}
	found, err := st.CopyVersion(ctx, tx, rows.CopyInput{
		SourceVersionID: int64(e.SourceVersion.ID), VersionID: int64(vid), RepoID: e.Target.ID, LowerID: n.lowerID, LowerVersion: n.lowerVersion,
		PublishedAt: at, Items: linked, SHA512: c.sha512,
		Files:         []rows.File{{Path: c.lead.Target.Path, SHA256: hexOf(c.lead.SHA256), Size: c.lead.Size}},
		Audit:         rows.Audit{RepoKey: e.Target.Name.String(), Actor: rows.Actor{ID: e.Actor}},
		Claim:         claim,
		CopiedFrom:    e.Source.Name.String(),
		ExtractNuspec: !holdsNuspec(c.others, n),
	})
	if err != nil {
		return err
	}
	if !found {
		return errs.E(errs.Conflict, errs.CodeConflict, n.declaredID+" "+n.lowerVersion+" left the source while the copy ran; it is not copied.")
	}
	if !c.reserved {
		return nil
	}
	// The bytes a restore's replay reserved the number for: the tombstone has done its work, as for a push (Q-NUGET-10).
	if gone, err := st.DeleteTombstone(ctx, tx, int64(vid)); err != nil || !gone {
		if err == nil {
			err = errs.E(errs.Internal, errs.CodeInternal, "The reservation of a NuGet version number could not be released by the package it was kept for.")
		}
		return err
	}
	return nil
}

// copyOntoStored decides a copy of a version the target holds: the same .nupkg is the same version, which gains the files it lacked
// with their symbol rows; other bytes of the package, its .nuspec or its symbols are refused, overwrite or not (R-NUGET-006,
// R-NUGET-020). The unit's savepoint takes back what an overwrite replaced.
func (f *Format) copyOntoStored(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, pkg formats.PackageRef, v formats.VersionID, n number, lead *formats.CopiedItem, others []formats.CopiedItem) error {
	if !lead.Unchanged {
		return versionExists(n)
	}
	linked := map[int64]int64{}
	for _, it := range others {
		switch {
		case it.Unchanged:
			continue
		case it.Replaced != nil && isSymbolFile(it.Target.Path):
			return errs.E(errs.Conflict, errs.CodeNuGetSymbolsExist,
				n.declaredID+" "+n.lowerVersion+" has a symbol package already; symbols must match the binaries of the immutable package, so other bytes are never accepted.")
		case it.Replaced != nil:
			return versionExists(n)
		}
		if err := e.Packages.LinkItem(ctx, it.Target, v, false); err != nil {
			return err
		}
		linked[it.Source.ID] = it.Target.ID
	}
	if len(linked) == 0 {
		return nil
	}
	if err := st.CopySymbols(ctx, tx, rows.CopyInput{
		SourceVersionID: int64(e.SourceVersion.ID), VersionID: int64(v), RepoID: e.Target.ID, LowerID: n.lowerID, LowerVersion: n.lowerVersion, Items: linked,
	}); err != nil {
		return err
	}
	_, _, err := e.Packages.BumpRevision(ctx, pkg)
	return err
}

// holdsNuspec says whether a copy takes the version's .nuspec along: a local source's version links it, a remote's does not, its cache
// keeping a .nuspec as it came, linked to no version (R-NUGET-015).
func holdsNuspec(items []formats.CopiedItem, n number) bool {
	p := NuspecPath(n.lowerID, n.lowerVersion)
	for _, it := range items {
		if it.Target.Path == p {
			return true
		}
	}
	return false
}

// isSymbolFile says whether a canonical path is a version's symbol package or a PDB extracted from it (R-NUGET-005 storage layout).
func isSymbolFile(path string) bool {
	return strings.HasSuffix(path, snupkgSuffix) || strings.Contains(path, "/"+canonSymbols+"/")
}

// copiedLead splits a unit's items into the copy of the source version's lead, its .nupkg, and the other items of the version.
func copiedLead(e formats.CopyEvent) (*formats.CopiedItem, []formats.CopiedItem) {
	var lead *formats.CopiedItem
	var others []formats.CopiedItem
	for i, it := range e.Items {
		switch {
		case it.Source.ID == e.SourceVersion.LeadItem:
			lead = &e.Items[i]
		case it.Version == e.SourceVersion.ID:
			others = append(others, it)
		}
	}
	return lead, others
}
