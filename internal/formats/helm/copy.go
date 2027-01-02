package helm

import (
	"context"
	"errors"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

var (
	_ formats.ItemsCopier = (*Format)(nil)
	_ formats.CopyFetcher = (*Format)(nil)
)

// CopyFetches implements formats.CopyFetcher (R-HELM-012, Q-HELM-41): a remote caches a chart's provenance file only when a client
// asked for it, so a copied version whose archive the remote holds without its `.prov` has the `.prov` fetched through the remote first.
// The upstream's 404 says that a version its index lists is unsigned, and it is copied without one; of a version the index dropped it says
// nothing of a signature, and the copy says so (sayUnknownProvenance).
func (*Format) CopyFetches(_ context.Context, _ formats.DataPorts, _ formats.RepoRef, paths []string) ([]formats.CopyFetch, error) {
	held := make(map[string]bool, len(paths))
	for _, p := range paths {
		held[p] = true
	}
	var out []formats.CopyFetch
	for _, p := range paths {
		if _, ok := archiveOf(p); ok && !held[p+suffixProvenance] {
			out = append(out, formats.CopyFetch{Path: p + suffixProvenance})
		}
	}
	return out, nil
}

// CopyFetchFailed implements formats.CopyFetcher (Q-HELM-41): a fetch of the provenance file that failed otherwise than with the
// upstream's 404 refuses the version, so that a signed chart never arrives in the target without its signature.
func (*Format) CopyFetchFailed(path string) error {
	return errs.E(errs.Conflict, errs.CodeHelmProvenanceUnavailable,
		"Whether the chart is signed could not be learned: the remote holds no "+pathBase(path)+" and did not get it.")
}

// OnItemsCopied implements formats.ItemsCopier (R-HELM-012, storage.md R-STOR-019, Q-HELM-38): a chart version copied into a local Helm
// repository is stored there as an upload of the same archive stores it, in the copy's transaction. The platform has linked the archive
// and its provenance file to the source's blobs at their own paths; the copier writes the target's rows and decides what an upload
// decides:
//
//   - under the target's revision row, raised so that the index lists the version: the version once (R-HELM-010), a tombstone taking
//     back its own archive only, and a name that differs from a held chart's only by case (Q-HELM-3), by the upload's own check;
//   - the chart's ownership and, for its first version, the auto claim, as the caller of the copy (storage.md Q-STOR-762);
//   - the version with the archive as its lead and the provenance file linked to it, the facts the index writes and the README and values
//     copied from the source's row (the platform's deprecation included), and package.published with the source repository.
//
// A version whose archive its remote did not read as an upload reads it is refused before a row of the target is written
// (checkCopiedChart, Q-HELM-901). One its remote's upstream no longer lists, which brought no provenance file, is taken with a note
// (sayUnknownProvenance, Q-HELM-15280).
//
// The provenance file the copy brings is held to the archive as an upload's is, whatever class the source has (checkCopiedProv,
// Q-HELM-900). It signs the archive's bytes and file name, which the copy keeps, so it verifies in the target as in the source. A version the target holds with the same archive is the same copy again: it takes a provenance file it lacked, and refuses another
// (helm_provenance_exists, Q-HELM-39). A move leaves the source the version's tombstone (OnItemsRemoved, reason move).
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	lead, prov := copiedChart(e)
	if lead == nil {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" brought no chart archive; it is not copied.")
	}
	if err := checkCopiedChart(ctx, tx, st, e, lead); err != nil {
		return err
	}
	if err := checkCopiedProv(ctx, st, e, lead, prov); err != nil {
		return err
	}
	if err := sayUnknownProvenance(ctx, tx, st, e, prov); err != nil {
		return err
	}
	name, ver := e.TargetPackage, e.TargetVersion
	// The package rows of an act of several charts are held already (LockPackages); the revision row comes after them. Two moves in
	// opposite directions between the same two repositories are ended by the database and run again (R-ARCH-019).
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, name, name)
	if err != nil {
		return err
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	if i := indexOfVersion(live, ver); i >= 0 && lead.Unchanged {
		return completeCopied(ctx, e, live[i], prov)
	}
	if _, err := st.RaiseRevision(ctx, tx, e.Target.ID); err != nil {
		return err
	}
	if err := admissible(ctx, st, tx, e.Target.ID, name, ver, lead.SHA256); err != nil {
		return err
	}
	if indexOfVersion(live, ver) >= 0 {
		return errs.E(errs.Conflict, errs.CodeHelmVersionExists,
			name+" "+e.SourceVersion.DisplayVersion+" is published; a published chart version is never replaced. Publish a new version.")
	}
	return storeCopied(ctx, tx, st, e, copiedVersion{pkg: pkg, first: len(live) == 0, lead: lead, prov: prov})
}

// checkCopiedChart refuses a version whose archive an upload would refuse (storage.md Q-STOR-741, Q-HELM-901): the source's row says so
// since the fill read the archive, so the copy reads no byte of it.
func checkCopiedChart(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, lead *formats.CopiedItem) error {
	r, found, err := st.ArchiveRead(ctx, tx, e.Source.ID, e.Package, e.Version)
	file := pathBase(lead.Target.Path)
	switch {
	case err != nil:
		return err
	case !found:
		return undescribed(e)
	case !r.Done:
		return untrusted.UploadRefusedBecause(file, "The remote "+e.Source.Name.String()+" holds the archive without having read it.")
	case r.Unreadable == chartarchive.UnreadableTooLarge:
		return untrusted.UploadRefusedBecause(file, "It is past a bound of what Quader reads of a chart, such as 256 MiB unpacked or 10,000 files.")
	case r.Unreadable != "":
		return untrusted.UploadWouldBeRefused(file, errs.CodeInvalidChart)
	}
	return nil
}

// undescribed is the refusal of a version the source holds no live row of.
func undescribed(e formats.CopyEvent) error {
	return errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" is not described in the source; it is not copied.")
}

// checkCopiedProv holds a provenance file the copy brings to the archive beside it, as an upload does (R-HELM-023, Q-HELM-900): it signs
// the archive's file name and names its SHA-256. A remote stores the file as its upstream sent it, possibly before the archive, so the
// copy reads its bytes, at most chartarchive.MaxProvenanceBytes; one the target holds already is not read again.
func checkCopiedProv(ctx context.Context, st Store, e formats.CopyEvent, lead, prov *formats.CopiedItem) error {
	if prov == nil || prov.Unchanged {
		return nil
	}
	file := pathBase(prov.Target.Path)
	if prov.Size > chartarchive.MaxProvenanceBytes {
		return untrusted.UploadRefusedBecause(file, "It is larger than 64 KiB, the most a provenance file has.")
	}
	data, err := st.StoredProvenance(ctx, sum32(prov.SHA256), prov.Size)
	if err != nil {
		return err
	}
	pf, err := chartarchive.ParseProvenance(data)
	if errors.Is(err, chartarchive.ErrInvalidProvenance) {
		return untrusted.UploadRefusedBecause(file, unreadProvenance(err))
	}
	if err != nil {
		return err
	}
	if why := foreignProvenance(pf, e.TargetPackage, e.SourceVersion.DisplayVersion, sum32(lead.SHA256)); why != "" {
		return untrusted.UploadRefusedBecause(file, why)
	}
	return nil
}

// noteProvenanceUnknown: the version came out of a remote whose upstream no longer lists it, without a provenance file.
const noteProvenanceUnknown = "helm_provenance_unknown"

// sayUnknownProvenance says of a version copied out of a remote without a provenance file that its signature is not known, where the
// upstream's index no longer lists it (Q-HELM-15280): of a listed one the upstream's 404 says that it is unsigned.
func sayUnknownProvenance(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, prov *formats.CopiedItem) error {
	if e.Source.Class != formats.Remote || prov != nil {
		return nil
	}
	entry, found, err := st.RemoteEntry(ctx, tx, e.Source.ID, e.Package, e.Version)
	if err != nil || found && entry.Display == e.SourceVersion.DisplayVersion {
		return err
	}
	remote := e.Source.Name.String()
	e.Say(formats.CopyNote{Code: noteProvenanceUnknown, Text: "The upstream of " + remote + " no longer lists " + e.Package + " " +
		e.SourceVersion.DisplayVersion + ", and " + remote + " got no provenance file of it: whether the chart was signed is not known."})
	return nil
}

// copiedVersion is a chart version the copier stores in the target.
type copiedVersion struct {
	pkg        formats.PackageRef
	first      bool
	lead, prov *formats.CopiedItem
}

// storeCopied writes the target's rows of a new version, as commitArchive and newVersion write those of an upload.
func storeCopied(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, c copiedVersion) error {
	name, ver := e.TargetPackage, e.TargetVersion
	target := formats.Target{Package: name, Version: ver, Path: c.lead.Target.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := e.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: c.first}); err != nil {
		return err
	}
	claim := ""
	if c.first {
		res, err := e.Packages.AutoClaim(ctx, name)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	facts := e.SourceVersion.Attributes
	id, err := e.Packages.InsertVersion(ctx, c.pkg, formats.NewVersion{
		Version: ver, DisplayVersion: e.SourceVersion.DisplayVersion, LeadItem: &c.lead.Target, Attributes: facts, CreatedBy: e.Actor,
	})
	if err != nil {
		return err
	}
	// The runtime and the dependencies the version declares (R-HELM-022), from the facts the source's version holds.
	if err := st.PutVersionFacts(ctx, tx, int64(id), facts); err != nil {
		return err
	}
	if c.prov != nil {
		if err := e.Packages.LinkItem(ctx, c.prov.Target, id, false); err != nil {
			return err
		}
	}
	found, err := st.CopyVersion(ctx, tx, e.Source.ID, e.Target.ID, e.Package, e.Version)
	if err != nil {
		return err
	}
	if !found {
		return undescribed(e)
	}
	return st.RecordPublished(ctx, tx, rows.Published{
		RepoKey: e.Target.Name.String(), Name: name, Version: ver, Path: c.lead.Target.Path, SHA256: sum32(c.lead.SHA256), Size: c.lead.Size,
		Actor: e.Actor, Claim: claim, CopiedFrom: e.Source.Name.String(),
	})
}

// completeCopied completes a version the target holds with the same archive: a provenance file the copy brought that the version lacked
// joins it, as POST api/prov adds it; one that replaced another is refused, since a version's provenance file is published once
// (R-HELM-010, Q-HELM-39).
func completeCopied(ctx context.Context, e formats.CopyEvent, held formats.VersionRow, prov *formats.CopiedItem) error {
	if prov == nil || prov.Unchanged {
		return nil
	}
	if prov.Replaced != nil {
		return errs.E(errs.Conflict, errs.CodeHelmProvenanceExists,
			e.TargetPackage+" "+held.DisplayVersion+" holds its provenance file already; a provenance file is published once per version.")
	}
	return e.Packages.LinkItem(ctx, prov.Target, held.ID, false)
}

// copiedChart picks a unit's archive, the copy of the source version's lead, and its provenance file, the archive's path with .prov.
func copiedChart(e formats.CopyEvent) (lead, prov *formats.CopiedItem) {
	for i, it := range e.Items {
		if it.Source.ID == e.SourceVersion.LeadItem {
			lead = &e.Items[i]
		}
	}
	if lead == nil {
		return nil, nil
	}
	for i, it := range e.Items {
		if p, ok := strings.CutSuffix(it.Target.Path, suffixProvenance); ok && p == lead.Target.Path {
			prov = &e.Items[i]
		}
	}
	return lead, prov
}
