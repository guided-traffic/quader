package terraform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// The copy of a module or a provider version to another local repository (formats/terraform.md R-TF-011, Q-TF-84, Q-TF-85; storage.md
// R-STOR-019): VersionClosure names the version's files without the publish's signature, which verifies with the source's key alone;
// OnItemsCopied writes the target's rows once the platform linked the files, and signs a provider version's SHA256SUMS with the
// target's keys. No byte is read: SHA256SUMS is rendered from the digests the platform holds.

var (
	_ formats.VersionCopier = Format{}
	_ formats.ItemsCopier   = Format{}
)

// VersionClosure implements formats.VersionCopier (Q-TF-84): the stored files of the version v.Version of v.Package at their own paths,
// read from the version's file rows. A provider version leaves out the signature file of its publish: the target signs the same SHA256SUMS
// with its own keys. A version keeps its name and number, since its files name both: the descriptor states no CopyRenames, so the
// platform refuses a rename before it asks (storage.md Q-STOR-771). A provider a remote cached
// is held in the mirror's layout under the upstream's signature, and no copy takes it (copy_not_supported).
func (Format) VersionClosure(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, v formats.CopyVersion) ([]formats.ClosureItem, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	files, err := st.VersionFiles(ctx, repo.ID, v.Package, v.Version)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, notFound("The repository holds no version " + v.Version + " of " + v.Package + ".")
	}
	if _, ok := SplitPackage(v.Package); ok {
		out := make([]formats.ClosureItem, 0, len(files))
		for _, f := range files {
			p := dirModules + "/" + v.Package + "/" + v.Version + "/" + f
			out = append(out, formats.ClosureItem{Source: p, Target: p})
		}
		return out, nil
	}
	pr, ok := SplitProvider(v.Package)
	if !ok || repo.Class != formats.Local {
		return nil, errs.E(errs.Unprocessable, errs.CodeCopyNotSupported,
			"A provider version is copied from the local repository it was published to: a remote holds the upstream's files under the upstream's signature.")
	}
	sig := pr.Release(v.Version).SumsSigName()
	out := make([]formats.ClosureItem, 0, len(files))
	for _, f := range files {
		if f == sig {
			continue
		}
		p := ProviderFilePath(v.Package, v.Version, f)
		out = append(out, formats.ClosureItem{Source: p, Target: p})
	}
	return out, nil
}

// OnItemsCopied implements formats.ItemsCopier (R-TF-011, Q-TF-84, Q-TF-85): a version copied into a local repository is stored there as
// a publish of the same files stores it, in the copy's transaction, and decided as a publish decides it:
//
//   - a tombstoned number is refused (terraform_version_deleted), and so is a number the target holds with other files
//     (terraform_version_exists); the same files again are the same version, and nothing changes;
//   - the package ownership of R-AUTHZ-018 and, for the first version of the name, the auto claim, as the caller of the copy;
//   - a provider version's SHA256SUMS is rendered from the copied zips' digests, must be the copied SHA256SUMS byte for byte, and is
//     signed with the keys that sign in the target, every signature a row; the version names the target's primary key as its signer;
//   - the version's rows, its files' rows, a module's README and a provider's documentation set are the source's, and package.published
//     names the files with the repository the copy took them from.
//
// A move's tombstone in the source is the source's removal hook's (R-TF-003), which refuses a move back.
func (f Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	if e.Target.Class != formats.Local {
		return errs.E(errs.Unprocessable, errs.CodeCopyNotSupported, "A Terraform version is copied into a local repository.")
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	name, ver := e.TargetPackage, e.TargetVersion
	display := e.SourcePackage.DisplayName
	if display == "" {
		display = name
	}
	var lead *formats.CopiedItem
	for i := range e.Items {
		if e.Items[i].Source.ID == e.SourceVersion.LeadItem {
			lead = &e.Items[i]
		}
	}
	if lead == nil {
		return errs.E(errs.Conflict, errs.CodeConflict, display+" "+ver+" brought no lead file from the source; it is not copied.")
	}
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, name, display)
	if err != nil {
		return err
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.Version == ver {
			return sameCopy(e, display, ver)
		}
	}
	if dead, err := st.Tombstoned(ctx, tx, e.Target.ID, name, ver); err != nil {
		return err
	} else if dead {
		return versionDeleted(display, ver)
	}
	c := copied{e: e, st: st, pkg: pkg, lead: lead, display: display, first: len(live) == 0}
	return c.store(ctx, tx)
}

// sameCopy decides a copy of a number the target holds: the same files are the same version again, anything else is refused, overwrite
// or not, since a version is sealed (R-TF-003, R-TF-006).
func sameCopy(e formats.CopyEvent, display, ver string) error {
	for _, it := range e.Items {
		if !it.Unchanged {
			return versionExists(display, ver)
		}
	}
	return nil
}

// copied is a version the copier stores in the target.
type copied struct {
	e       formats.CopyEvent
	st      Store
	pkg     formats.PackageRef
	lead    *formats.CopiedItem
	display string
	first   bool
}

// store writes the target's version as commitModule and commitProvider write a publish's.
func (c copied) store(ctx context.Context, tx formats.Tx) error {
	e := c.e
	name, ver := e.TargetPackage, e.TargetVersion
	attrs := e.SourceVersion.Attributes
	var sigs []rows.Signature
	if a, ok := providerAttributesOf(attrs); ok {
		rendered, err := c.provenSums(a)
		if err != nil {
			return err
		}
		if sigs, err = c.st.Sign(ctx, e.Target.ID, rendered); err != nil {
			return err
		}
		a.SignedBy = sigs[0].Fingerprint
		if attrs, err = json.Marshal(a); err != nil {
			return err
		}
	}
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
	vid, err := e.Packages.InsertVersion(ctx, c.pkg, formats.NewVersion{
		Version: ver, DisplayVersion: e.SourceVersion.DisplayVersion, LeadItem: &c.lead.Target, Attributes: attrs, CreatedBy: e.Actor,
	})
	if err != nil {
		return err
	}
	linked := map[int64]int64{}
	files := make([]rows.PublishedFile, 0, len(e.Items))
	for _, it := range e.Items {
		linked[it.Source.ID] = it.Target.ID
		files = append(files, rows.PublishedFile{Path: it.Target.Path, SHA256: sum32(it.SHA256), Size: it.Size})
		if it.Source.ID == c.lead.Source.ID {
			continue
		}
		if err := e.Packages.LinkItem(ctx, it.Target, vid, false); err != nil {
			return err
		}
	}
	if _, _, err := e.Packages.BumpRevision(ctx, c.pkg); err != nil {
		return err
	}
	in := rows.CopyInput{
		SourceRepoID: e.Source.ID, TargetRepoID: e.Target.ID, Name: name, Version: ver, PublishedBy: publisherOfCopy(e),
		Items: linked,
	}
	if len(sigs) > 0 {
		in.SignedBy = sigs[0].Fingerprint
	}
	found, err := c.st.CopyVersion(ctx, tx, in)
	if err != nil {
		return err
	}
	if !found {
		return errs.E(errs.Conflict, errs.CodeConflict, c.display+" "+ver+" left the source while the copy ran; it is not copied.")
	}
	if len(sigs) > 0 {
		if err := c.st.PutSignatures(ctx, tx, e.Target.ID, name, ver, sigs, ""); err != nil {
			return err
		}
	}
	pub := rows.Published{RepoID: e.Target.ID, Package: name, Version: ver, Actor: e.Actor, Files: files, Claim: claim, CopiedFrom: e.Source.Name.String()}
	return c.st.RecordPublished(ctx, tx, pub)
}

// provenSums checks a copied provider version's files with provenSums (Q-TF-84): the target signs nothing the source's publish did
// not seal.
func (c copied) provenSums(a providerAttributes) ([]byte, error) {
	e := c.e
	at := map[string][]byte{}
	for _, it := range e.Items {
		at[it.Target.Path] = it.SHA256
	}
	rendered, fault := provenSums(e.Package, e.Version, a, at)
	if fault != "" {
		return nil, errs.E(errs.Conflict, errs.CodeConflict, c.display+" "+e.Version+" is not whole in the source: "+fault+"; it is not copied.")
	}
	return rendered, nil
}

// provenSums renders the SHA256SUMS of the provider version ver of pkg from the digests of the zips its attributes name and checks it
// against the version's files, digests by their paths: every zip holds the bytes the version names, and the SHA256SUMS is what those
// digests render. It answers the rendered SHA256SUMS, or what does not hold. A copy and a restore sign only what it answers (Q-TF-84,
// Q-TF-59); nothing is read from the blobs.
func provenSums(pkg, ver string, a providerAttributes, digests map[string][]byte) ([]byte, string) {
	zips := make(map[string][]byte, len(a.Platforms))
	for _, p := range a.Platforms {
		d, ok := digests[ProviderFilePath(pkg, ver, p.File)]
		if !ok || hex.EncodeToString(d) != p.SHA256 {
			return nil, p.File + " does not hold the bytes the version names"
		}
		zips[p.File] = d
	}
	rendered := renderSHA256SUMS(zips)
	pr, _ := SplitProvider(pkg)
	sums, ok := digests[ProviderFilePath(pkg, ver, pr.Release(ver).SumsName())]
	if d := sha256.Sum256(rendered); !ok || !bytes.Equal(d[:], sums) {
		return nil, "its SHA256SUMS is not what its zips' digests render"
	}
	return rendered, ""
}

// publisherOfCopy is the principal the target's rows record as the version's publisher: the copy's actor, or nobody.
func publisherOfCopy(e formats.CopyEvent) string {
	if e.Actor == "" {
		return nobody
	}
	return e.Actor
}
