package rubygems

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// The copy of a gem version to another local repository (R-GEMS-013, storage.md R-STOR-019): VersionClosure names the version's .gem of
// every platform with the attestations kept beside each, OnItemsCopied writes the target's rows once the platform linked those items to
// the source's blobs. No byte is read: the target's rows are the source's, and its index is rendered from them.

var (
	_ formats.VersionCopier = (*Format)(nil)
	_ formats.ItemsCopier   = (*Format)(nil)
)

// VersionClosure implements formats.VersionCopier (R-GEMS-013): the closure of a version is its live .gem of each platform, each with the
// attestations its push kept beside it (R-GEMS-009), every one at its own path. The attestations are items no version links, so the items
// of the version's row alone would leave them behind. A gem keeps its name and version, which stand in its file's name and
// specification: the descriptor states no CopyRenames.
func (f *Format) VersionClosure(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, v formats.CopyVersion) ([]formats.ClosureItem, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	files, err := st.Files(ctx, nil, repo.ID, keyOf(repo.Class, v.Package))
	if err != nil {
		return nil, err
	}
	var out []formats.ClosureItem
	for _, r := range files {
		if r.Name != v.Package || r.Version != v.Version || r.State != rows.StateLive {
			continue
		}
		p := gemPathOf(r)
		out = append(out, formats.ClosureItem{Source: p, Target: p})
		if r.Attestations {
			out = append(out, formats.ClosureItem{Source: p + attestationsSuffix, Target: p + attestationsSuffix})
		}
	}
	if len(out) == 0 {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no .gem of version "+v.Version+" of "+v.Package+".")
	}
	return out, nil
}

// copiedGem is a .gem among a copy's items with the source's row of it.
type copiedGem struct {
	item formats.CopiedItem
	row  rows.File
}

// OnItemsCopied implements formats.ItemsCopier (R-GEMS-013, storage.md R-STOR-019): a version copied into a local RubyGems repository is
// stored there as its pushes store it, in the copy's transaction. The copier reads no byte and decides what a push decides (R-GEMS-009,
// R-GEMS-010), as the caller of the copy:
//
//   - under the gem's package row and its fold's row: the name's spelling (409), each file once by its name and its SHA-256 and a
//     content-addressable build once per platform and Ruby, among the copy's own files too, the same file at the same place being the same copy again, a file in the
//     target's trash and a younger tombstone of other bytes refusing it, a version written otherwise than an equal one refused, as are
//     other attestations of a .gem the target holds, while those it has none of are noted at it (Q-STOR-862);
//   - the package's ownership and, for its first version, the auto claim (storage.md Q-STOR-762); of files that join a version the target
//     holds the host decides it (Q-STOR-861);
//   - the version with the first new .gem as its lead, or the files joined to the version the target holds; the source's rows with their
//     specification, info line and publish time (Q-GEMS-39); the yank of the target's version where it is yanked, else each
//     file's own; the .gem's properties, the gem's info MD5, package.published with the source repository and what the version declares
//     (R-GEMS-025).
//
// A move leaves the source each file's tombstone (OnItemsRemoved, reason move).
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	gems, err := copiedGems(ctx, st, tx, e)
	if err != nil {
		return err
	}
	name, fold := e.TargetPackage, keyOf(e.Target.Class, e.TargetPackage)
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, name, name)
	if err != nil {
		return err
	}
	if held, err := st.LockGem(ctx, tx, e.Target.ID, fold, name); err != nil {
		return err
	} else if held != name {
		return nameTaken(name, held)
	}
	var fresh []copiedGem
	var files []rows.File
	now := time.Now()
	for _, g := range gems {
		v, err := gemver.Parse(g.row.Version)
		if err != nil {
			return undescribed(e)
		}
		k := fileKey{fold: fold, name: name, platform: g.row.Platform, v: v, sha256: g.row.SHA256, build: buildOf(g.row), placed: true}
		repeat, held, err := admissible(ctx, st, tx, e.Target.ID, k, now)
		if err != nil {
			return err
		}
		files = held
		if repeat == nil {
			for _, before := range fresh {
				if err := k.beside(before.row, now); err != nil {
					return err
				}
			}
			fresh = append(fresh, g)
			continue
		}
		if replacedAt(e.Items, g.item.Target.Path+attestationsSuffix) {
			return errs.E(errs.Conflict, errs.CodeRubyGemsVersionExists,
				"This version of "+name+" ("+k.label()+") is already published with other attestations. Publish a new version.")
		}
		if err := noteAttestations(ctx, st, tx, e, *repeat); err != nil {
			return err
		}
	}
	if len(fresh) == 0 {
		// The target holds every file with the same bytes: the same copy again changes nothing, and attestations it brought are in no document
		// of the index.
		return nil
	}
	vid, claim, err := joinCopied(ctx, e, pkg, fresh)
	if err != nil {
		return err
	}
	if err := storeCopied(ctx, tx, st, e, pkg, fresh, files, claim); err != nil {
		return err
	}
	// What the version declares is what its live files declare together, the copied ones with those the target held (R-GEMS-025).
	return st.PutVersionFacts(ctx, tx, int64(vid), e.Target.ID, fold, e.TargetVersion)
}

// noteAttestations notes at the target's row held of a .gem that the copy stored its attestations beside it, which the target lacked: a
// later copy of the version takes them along, and a removal of the .gem removes them (R-GEMS-013, storage.md Q-STOR-862).
func noteAttestations(ctx context.Context, st Store, tx formats.Tx, e formats.CopyEvent, held rows.File) error {
	path := gemPathOf(held) + attestationsSuffix
	if !slices.ContainsFunc(e.Items, func(it formats.CopiedItem) bool { return it.Target.Path == path && !it.Unchanged }) {
		return nil
	}
	found, err := st.SetAttestations(ctx, tx, held)
	if err == nil && !found {
		return errs.E(errs.Internal, errs.CodeInternal, "rubygems: the row of "+gemFile(gemPathOf(held))+" was not found under its gem's lock")
	}
	return err
}

// replacedAt reports whether the copy replaced another content at the target path.
func replacedAt(items []formats.CopiedItem, path string) bool {
	return slices.ContainsFunc(items, func(it formats.CopiedItem) bool { return it.Target.Path == path && it.Replaced != nil })
}

// copiedGems picks the copy's .gem files with the source's live rows of them; a .gem whose bytes are not the row's is refused.
func copiedGems(ctx context.Context, st Store, tx formats.Tx, e formats.CopyEvent) ([]copiedGem, error) {
	src, err := st.Files(ctx, tx, e.Source.ID, keyOf(e.Source.Class, e.Package))
	if err != nil {
		return nil, err
	}
	var out []copiedGem
	for _, it := range e.Items {
		full, ok := names.ParseGemPath(it.Target.Path)
		if !ok {
			continue
		}
		i := slices.IndexFunc(src, func(r rows.File) bool {
			return r.Name == full.Name && r.Version == full.Version.String() && r.Platform == full.Platform && r.State == rows.StateLive
		})
		if i < 0 {
			continue
		}
		if r := src[i]; r.Name != e.Package || r.Version != e.Version || string(it.SHA256) != string(r.SHA256[:]) {
			return nil, undescribed(e)
		}
		out = append(out, copiedGem{item: it, row: src[i]})
	}
	if len(out) == 0 {
		return nil, errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" brought no .gem; it is not copied.")
	}
	return out, nil
}

// copiedYank is the yank a copied file takes in the target, which holds files of the gem: that of the target's version where it is yanked,
// else the one the file has in the source, so that a copy never lists a yanked file again (Q-GEMS-39).
func copiedYank(files []rows.File, version string, source rows.File) (yanked bool, reason string) {
	if yanked, reason = versionYank(files, version); yanked {
		return yanked, reason
	}
	return source.Yanked, source.YankReason
}

// joinCopied links the new files to the version the target holds, or creates the version with the first new .gem as its lead after the
// ownership check (and the auto claim of a first version). It returns the version.
func joinCopied(ctx context.Context, e formats.CopyEvent, pkg formats.PackageRef, fresh []copiedGem) (vid formats.VersionID, claim string, err error) {
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return 0, "", err
	}
	if i := slices.IndexFunc(live, func(v formats.VersionRow) bool { return v.Version == e.TargetVersion }); i >= 0 {
		v := live[i]
		for j, g := range fresh {
			if err := e.Packages.LinkItem(ctx, g.item.Target, v.ID, v.LeadItem == 0 && j == 0); err != nil {
				return 0, "", err
			}
		}
		return v.ID, "", nil
	}
	first := len(live) == 0
	lead := fresh[0].item.Target
	target := formats.Target{Package: e.TargetPackage, Version: e.TargetVersion, Path: lead.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := e.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return 0, "", err
	}
	if first {
		res, err := e.Packages.AutoClaim(ctx, e.TargetPackage)
		if err != nil {
			return 0, "", err
		}
		claim = res.String()
	}
	id, err := e.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: e.TargetVersion, DisplayVersion: e.TargetVersion, LeadItem: &lead, Attributes: e.SourceVersion.Attributes, CreatedBy: e.Actor,
	})
	if err != nil {
		return 0, "", err
	}
	for _, g := range fresh[1:] {
		if err := e.Packages.LinkItem(ctx, g.item.Target, id, false); err != nil {
			return 0, "", err
		}
	}
	return id, claim, nil
}

// storeCopied writes the target's rows of the new files, which join the gem's files the target holds, their properties, the gem's info MD5,
// the package's revision and package.published of each file.
func storeCopied(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, pkg formats.PackageRef, fresh []copiedGem, files []rows.File, claim string) error {
	from, fold := keyOf(e.Source.Class, e.Package), keyOf(e.Target.Class, e.TargetPackage)
	for _, g := range fresh {
		yanked, reason := copiedYank(files, e.TargetVersion, g.row)
		found, err := st.CopyFile(ctx, tx, rows.CopiedFile{
			FromRepoID: e.Source.ID, ToRepoID: e.Target.ID, FromFold: from, Fold: fold, Version: g.row.Version, Platform: g.row.Platform,
			Yanked: yanked, YankReason: reason,
		})
		if err != nil {
			return err
		}
		if !found {
			return undescribed(e)
		}
		spec, err := keptSpec(ctx, st, e.Source.ID, from, g.row)
		if err != nil {
			return err
		}
		props := properties(spec)
		props[propVersion] = g.row.Version // as the source's .gem has it: a remote's is its path's (filledGem.listedAs)
		if err := e.Packages.SetProperties(ctx, g.item.Target, props); err != nil {
			return err
		}
	}
	if err := refreshInfo(ctx, st, tx, e.Target.ID, fold); err != nil {
		return err
	}
	if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
		return err
	}
	for i, g := range fresh {
		pub := rows.Published{
			RepoKey: e.Target.Name.String(), Name: e.TargetPackage, Version: g.row.Version, Platform: g.row.Platform,
			Path: g.item.Target.Path, SHA256: g.row.SHA256, Size: g.item.Size, Actor: e.Actor, CopiedFrom: e.Source.Name.String(),
		}
		if i == 0 {
			pub.Claim = claim
		}
		if err := st.RecordPublished(ctx, tx, pub); err != nil {
			return err
		}
	}
	return nil
}

// keptSpec reads the specification the source's committed row keeps, for the .gem's properties in the target: the port reads it outside
// the copy's transaction, which holds the target's row uncommitted.
func keptSpec(ctx context.Context, st Store, repoID int64, fold string, r rows.File) (gemfile.Spec, error) {
	row, found, err := st.Spec(ctx, repoID, fold, r.Version, r.Platform)
	if err != nil {
		return gemfile.Spec{}, err
	}
	var spec gemfile.Spec
	if !found || json.Unmarshal(row.Spec, &spec) != nil {
		return gemfile.Spec{}, errs.E(errs.Internal, errs.CodeInternal, "rubygems: the kept specification of "+r.Name+" "+r.Version+" does not read")
	}
	return spec, nil
}

// undescribed is the 409 of a copied .gem the source holds no live row of.
func undescribed(e formats.CopyEvent) error {
	return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" is not described in the source; it is not copied.")
}
