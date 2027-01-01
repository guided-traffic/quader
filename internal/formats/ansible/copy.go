package ansible

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
)

// The copy of a collection version to another repository (storage.md R-STOR-019, ansible.md R-ANS-012): the version is its archive at
// its canonical path, the same in every class, so the platform's closure (the items of the version) is the format's and no
// VersionCopier is needed. OnItemsCopied writes the target's rows from the source's; no byte is read.

var _ formats.ItemsCopier = (*Format)(nil)

// noActor is the publisher of a version a request without an actor wrote, as the publish records it.
const noActor = "00000000-0000-0000-0000-000000000000"

// OnItemsCopied implements formats.ItemsCopier (R-ANS-012, Q-ANS-156, Q-ANS-157): a collection version copied into a local repository is
// stored there as its publish stores it, in the copy's transaction, from the source's rows:
//
//   - the package ownership of R-AUTHZ-018 and, for the name's first version, the auto claim of R-REPO-023, as the caller of the copy
//     (Q-STOR-762);
//   - a number the target holds a tombstone of is refused (ansible_version_tombstoned), also with the bytes the tombstone holds: only an
//     administrator's clearing or the restore of the archive from the target's trash can lifts it (Q-ANS-156); a number the target stores
//     with the same archive changes nothing, with other bytes it is refused (ansible_version_exists);
//   - the version row (the collection's metadata, its dependencies and runtime facts) with package.published, which names the source;
//     the posted signatures of the version (signatures.md R-SIG-031), whose attachments the platform copies with the archive, and the
//     signatures a remote source's upstream named in the version document, which the target holds as posted (Q-ANS-160);
//   - the documentation and the changelog, copied when the source generated them from the archive; otherwise (a remote's, which its
//     upstream wrote, or none) the target's reindex is queued, which generates them from the archive as a publish would (Q-ANS-157).
//
// No import task is recorded: a copy imports nothing a client polls for.
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	st, err := storeOf(e.Data)
	if err != nil {
		return err
	}
	lead, ok := copiedLead(e)
	if !ok {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" has no archive in the source; it is not copied.")
	}
	name, stored := e.Package, e.SourceVersion.Version
	ns, coll, _ := collection.SplitName(name)
	if lead.Target.Path != ArtifactPath(ns, coll, stored) {
		return errs.E(errs.Unprocessable, errs.CodeRenameNotSupported,
			"A collection is copied under its own name and version: both are written in its archive's MANIFEST.json.")
	}
	src, found, err := st.Version(ctx, e.Source.ID, name, stored)
	if err != nil {
		return err
	}
	if !found {
		// A publish and a remote's fill write the row in the transaction that stores the archive (R-ANS-008, Q-ANS-76): nothing writes a
		// missing one later.
		return errs.E(errs.Conflict, errs.CodeConflict, name+" "+stored+" is not described in the source; it is not copied.")
	}
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, name, name)
	if err != nil {
		return err
	}
	first, done, err := copyNumberFree(ctx, st, e, pkg, lead, name, stored)
	if err != nil || done {
		return err
	}
	target := formats.Target{Package: name, Version: stored, Path: lead.Target.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := e.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	info := rows.PublishInfo{CopiedFrom: e.Source.Name.String()}
	if first {
		res, err := e.Packages.AutoClaim(ctx, name)
		if err != nil {
			return err
		}
		info.Claim = res.String()
	}
	if err := linkCopied(ctx, e, pkg, lead, stored); err != nil {
		return err
	}
	_, at, err := e.Packages.BumpRevision(ctx, pkg)
	if err != nil {
		return err
	}
	props := map[string]string{"ansible.namespace": ns, "ansible.name": coll}
	if src.RequiresAnsible != "" {
		props["ansible.requires_ansible"] = src.RequiresAnsible
	}
	if err := e.Packages.SetProperties(ctx, lead.Target, props); err != nil {
		return err
	}
	by := e.Actor
	if by == "" {
		by = noActor
	}
	au := rows.Audit{RepoKey: e.Target.Name.String(), Actor: rows.Actor{ID: e.Actor}}
	sv, err := version.Parse(stored)
	if err != nil {
		return versionInvalid(stored)
	}
	if err := st.PutVersion(ctx, tx, rows.VersionRow{
		RepoID: e.Target.ID, Name: name, Version: stored, SortKey: version.SortKey(sv), ItemID: lead.Target.ID, SHA256: sumOf(lead.SHA256),
		Size: lead.Size, RequiresAnsible: src.RequiresAnsible, Dependencies: src.Dependencies, CollectionInfo: src.CollectionInfo,
		PublishedBy: by, PublishedAt: at,
	}, au, info); err != nil {
		return err
	}
	if err := st.CopySignatures(ctx, tx, rows.SignatureCopy{
		FromRepo: e.Source.ID, ToRepo: e.Target.ID, Name: name, Version: stored, ItemID: lead.Target.ID, Path: lead.Target.Path,
		SHA256: sumOf(lead.SHA256), By: by,
	}); err != nil {
		return err
	}
	return copyDocs(ctx, tx, st, e, name, stored)
}

// copiedLead is the copy of the source version's lead item, the archive.
func copiedLead(e formats.CopyEvent) (formats.CopiedItem, bool) {
	for _, it := range e.Items {
		if it.Source.ID == e.SourceVersion.LeadItem {
			return it, true
		}
	}
	return formats.CopiedItem{}, false
}

// copyNumberFree applies the publish's immutability rule and the target's tombstone to a copy, under the package row lock the caller
// holds (Q-ANS-156).
// done is true for a number the target stores with the copied archive already: the copy repeats one that committed, and changes nothing.
func copyNumberFree(ctx context.Context, st Store, e formats.CopyEvent, pkg formats.PackageRef, lead formats.CopiedItem, name, stored string) (first, done bool, err error) {
	if _, tombstoned, err := st.Tombstoned(ctx, e.Target.ID, name, stored); err != nil {
		return false, false, err
	} else if tombstoned {
		return false, false, versionTombstoned(name, stored)
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return false, false, err
	}
	for _, v := range live {
		if !version.Same(v.Version, stored) {
			continue
		}
		if v.Version == stored && v.LeadItem == lead.Target.ID && lead.Unchanged && len(lead.Replaced) == 0 {
			return false, true, nil
		}
		return false, false, versionExists(name, stored)
	}
	return len(live) == 0, false, nil
}

// linkCopied creates the target's version with the archive as its lead, and links every other copied item of the source version to it.
func linkCopied(ctx context.Context, e formats.CopyEvent, pkg formats.PackageRef, lead formats.CopiedItem, stored string) error {
	v := e.SourceVersion
	display := v.DisplayVersion
	if display == "" {
		display = stored
	}
	vid, err := e.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: stored, DisplayVersion: display, LeadItem: &lead.Target, Attributes: v.Attributes, CreatedBy: e.Actor,
	})
	if err != nil {
		return err
	}
	for _, it := range e.Items {
		if it.Source.ID == lead.Source.ID || it.Version != v.ID {
			continue
		}
		if err := e.Packages.LinkItem(ctx, it.Target, vid, false); err != nil {
			return err
		}
	}
	return nil
}

// copyDocs writes the target's documentation of a copied version (Q-ANS-157): the source's rows when the source generated them from the
// archive, as the target's publish would have; otherwise the target's reindex, which generates them from the archive.
func copyDocs(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, name, stored string) error {
	d, found, err := st.DocSet(ctx, e.Source.ID, name, stored)
	if err != nil {
		return err
	}
	if !found || d.Source != rows.DocSourceGenerated {
		return st.QueueReindex(ctx, tx, e.Target.ID, name, stored, e.Actor)
	}
	texts := d.ArchiveTexts() // the refusals of its roles (R-ANS-052); the changelog and the fragments are read below
	cl, has, err := st.DocChangelog(ctx, e.Source.ID, name, stored)
	if err != nil {
		return err
	}
	if has {
		texts.Changelog = &cl
	}
	if texts.Fragments, err = st.DocFragments(ctx, e.Source.ID, name, stored, nil); err != nil {
		return err
	}
	if err := st.PutArchiveTexts(ctx, tx, e.Target.ID, name, stored, texts); err != nil {
		return err
	}
	return st.PutDocs(ctx, tx, e.Target.ID, name, stored, d)
}
