package terraform

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cachedversions"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
)

// nobody is the principal of a commit without one, which the rows record as their publisher.
const nobody = "00000000-0000-0000-0000-000000000000"

var _ formats.ItemsRestorer = Format{}

// OnCommit runs in the transaction that wrote an item (R-TF-004, R-TF-006). The archive of a module publish, and the lead zip of a
// provider publish, create the package row if absent, check the number and its tombstone under the package row lock, claim the name,
// and store the generic version with its attributes and the format's rows; every further file of a provider publish is linked to that
// version. Anything else that reaches a local repository is refused: a version enters only through an upload route.
func (f Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	if c.Origin == formats.OriginFill {
		return commitFill(ctx, tx, st, c)
	}
	switch p := c.Payload.(type) {
	case *publish:
		return f.commitModule(ctx, tx, st, c, p)
	case *providerPublish:
		return f.commitProvider(ctx, tx, st, c, p)
	case *providerCompanion:
		return commitProviderFile(ctx, tx, st, c, p)
	}
	return errs.E(errs.Conflict, errs.CodeConflict, uploadOnly)
}

// commitModule stores the version of a module's archive.
func (f Format) commitModule(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, p *publish) error {
	pkgName := p.module.Package()
	ins, err := insertVersion(ctx, tx, st, c, p.guard, pkgName, p.module.Display(), p.version, versionAttributes{Archive: p.archive})
	if err != nil {
		return err
	}
	at := ins.at
	if err := c.Packages.SetProperties(ctx, c.Item, properties(p.module, p.archive)); err != nil {
		return err
	}
	sum := sum32(c.Digests.SHA256)
	if err := st.PutVersion(ctx, tx, rows.Version{
		RepoID: c.Repo.ID, Name: pkgName, Version: p.version, Kind: rows.KindModule, SortKey: version.Key(p.version),
		PublishedBy: publisherOf(c), PublishedAt: at,
		Readme: p.doc.Readme, Interface: p.doc.Interface, Views: p.doc.Views,
		Files: []rows.File{{Name: archiveFile(p.archive), ItemID: c.Item.ID, SHA256: sum, Size: c.Size}},
	}); err != nil {
		return err
	}
	pub := rows.Published{
		RepoID: c.Repo.ID, Package: pkgName, Version: p.version, Actor: c.Actor,
		Files: []rows.PublishedFile{{Path: c.Path.Path, SHA256: sum, Size: c.Size}},
	}
	p.guard.guards(&pub, ins.claim, ins.ownFirst)
	return st.RecordPublished(ctx, tx, pub)
}

// inserted is what insertVersion stored: the generic version, the time of the package's new revision, and for a name's first version
// the auto claim's outcome.
type inserted struct {
	id formats.VersionID
	at time.Time
	// ownFirst says that the version is the first of the name that is no upstream's.
	ownFirst bool
	claim    string
}

// insertVersion stores the generic version of a publish's lead under the package row lock (R-TF-003): the lock first, so that the
// number and tombstone checks read after it and a publish racing a deletion of the same number sees the version or its tombstone, never
// neither; then the ownership claim of the name, for its first own version the namespace auto claim (R-REPO-023, R-TF-020), the version with
// its attributes, and the package's new revision.
func insertVersion(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, g publishGuard, pkgName, display, ver string, attributes any) (inserted, error) {
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, pkgName, display)
	if err != nil {
		return inserted{}, err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return inserted{}, err
	}
	if dead, err := st.Tombstoned(ctx, tx, c.Repo.ID, pkgName, ver); err != nil {
		return inserted{}, err
	} else if dead {
		return inserted{}, versionDeleted(display, ver)
	}
	for _, v := range live {
		if v.Version == ver {
			// The path of the lead was free and the number is stored: another publish took the number meanwhile.
			return inserted{}, versionExists(display, ver)
		}
	}
	ownFirst, err := g.firstVersion(formats.OwnVersions(live), display)
	if err != nil {
		return inserted{}, err
	}
	target := formats.Target{Package: pkgName, Version: ver, Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return inserted{}, err
	}
	out := inserted{ownFirst: ownFirst}
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, pkgName)
		if err != nil {
			return inserted{}, err
		}
		out.claim = res.String()
	}
	attrs, err := json.Marshal(attributes)
	if err != nil {
		return inserted{}, err
	}
	if out.id, err = c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: ver, DisplayVersion: ver, LeadItem: &c.Item, Attributes: attrs, CreatedBy: c.Actor,
	}); err != nil {
		return inserted{}, err
	}
	_, out.at, err = c.Packages.BumpRevision(ctx, pkg)
	return out, err
}

// commitProvider stores the version of a provider publish with its lead zip (R-TF-006): the generic version with the protocols,
// platforms and signing key as its attributes, the format's rows, the signatures of a rotation's next key (R-TF-021), the documentation
// the publish carried (R-TF-023), and package.published naming every file of the publish. The
// companions' OnCommit link their items to the version afterwards, in the same transaction.
func (f Format) commitProvider(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, p *providerPublish) error {
	pkgName := p.provider.Package()
	ins, err := insertVersion(ctx, tx, st, c, p.guard, pkgName, p.provider.Display(), p.version, p.attributes())
	if err != nil {
		return err
	}
	p.versionID, p.at = ins.id, ins.at
	at := ins.at
	if c.Inspection != nil {
		if err := c.Packages.SetProperties(ctx, c.Item, c.Inspection.Properties); err != nil {
			return err
		}
	}
	if err := st.PutVersion(ctx, tx, p.row(c, at, rows.File{Name: p.lead, ItemID: c.Item.ID, SHA256: sum32(c.Digests.SHA256), Size: c.Size, H1: p.leadH1})); err != nil {
		return err
	}
	if err := st.PutSignatures(ctx, tx, c.Repo.ID, pkgName, p.version, p.sigs, p.signedBy); err != nil {
		return err
	}
	if p.docs != nil {
		if err := st.PutDocSet(ctx, tx, c.Repo.ID, pkgName, p.version, *p.docs); err != nil {
			return err
		}
	}
	files := make([]rows.PublishedFile, 0, len(p.files))
	for _, f := range p.files {
		files = append(files, rows.PublishedFile{Path: f.path, SHA256: f.sum, Size: f.size})
	}
	pub := rows.Published{RepoID: c.Repo.ID, Package: pkgName, Version: p.version, Actor: c.Actor, Files: files}
	p.guard.guards(&pub, ins.claim, ins.ownFirst)
	return st.RecordPublished(ctx, tx, pub)
}

// commitProviderFile links a further file of a provider publish to the version its lead stored and writes its row.
func commitProviderFile(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, p *providerCompanion) error {
	if p.pub.versionID == 0 {
		return errs.E(errs.Internal, errs.CodeInternal, "terraform: a file of a provider publish committed before its lead")
	}
	if err := c.Packages.LinkItem(ctx, c.Item, p.pub.versionID, false); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, p.properties); err != nil {
		return err
	}
	return st.PutVersion(ctx, tx, p.pub.row(c, p.pub.at, rows.File{Name: p.file, ItemID: c.Item.ID, SHA256: sum32(c.Digests.SHA256), Size: c.Size, H1: p.h1}))
}

// row is the format's row of the version with one of its files.
func (p *providerPublish) row(c formats.CommitEvent, at time.Time, f rows.File) rows.Version {
	return rows.Version{
		RepoID: c.Repo.ID, Name: p.provider.Package(), Version: p.version, Kind: rows.KindProvider, SortKey: version.Key(p.version),
		PublishedBy: publisherOf(c), PublishedAt: at, Protocols: p.protocols, SignedBy: p.signedBy, Files: []rows.File{f},
	}
}

// publisherOf is the principal a row records: the commit's actor, or nobody.
func publisherOf(c formats.CommitEvent) string {
	if c.Actor == "" {
		return nobody
	}
	return c.Actor
}

func sum32(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}

// removedVersion is an archive of a version among the items of a removal or a restore.
type removedVersion struct {
	version, kind string
	// item is the version's lead among the items: a module's archive, a provider's first zip (else any file of the version), whose
	// digest the tombstone records.
	item formats.RemovedItem
	lead bool
	// versions are the generic versions the items belonged to.
	versions []formats.VersionID
}

// archivesOf sorts the items of an event by package and version: a module's archive at its canonical path, and any file of a provider
// version (a zip, a SHA256SUMS, a signature, a file of the publisher), is its version; any other item is not the format's. The files
// of a provider version are sealed together (R-TF-006), so the removal of any of them is the removal of the version.
func archivesOf(items []formats.RemovedItem) map[string][]removedVersion {
	out := map[string][]removedVersion{}
	idx := map[string]int{}
	for _, it := range items {
		var pkg, ver, kind string
		var lead bool
		if s, ok := ParsePath(it.Item.Path); ok && s.Archive != "" {
			pkg, ver, kind, lead = s.Package, s.Version, rows.KindModule, true
		} else if p, ok := ParseProviderPath(it.Item.Path); ok && p.File != "" {
			pkg, ver, kind, lead = p.Package, p.Version, rows.KindProvider, p.Kind == providerFileZip
		} else {
			continue
		}
		k := pkg + "\x00" + ver
		i, seen := idx[k]
		if !seen {
			i = len(out[pkg])
			idx[k] = i
			out[pkg] = append(out[pkg], removedVersion{version: ver, kind: kind, item: it, lead: lead})
		}
		r := &out[pkg][i]
		if lead && !r.lead {
			r.item, r.lead = it, true
		}
		if it.Version != 0 && !slices.Contains(r.versions, it.Version) {
			r.versions = append(r.versions, it.Version)
		}
	}
	return out
}

func sortedKeys(m map[string][]removedVersion) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// OnItemsRemoved runs in the transaction that removed files of a repository (R-TF-011): the deletion of a version through the management
// API, a raw delete through /files/, a move out of the repository and the purge of the trash. The removal of a module's archive, or of
// any file of a provider version, is the removal of the version: its generic version goes to the trash with it (or away, unless it is
// trashed), its number is tombstoned, and the revision of the package is raised so that the version list stops naming it. The format's
// row stays while the files are in the trash, so that a restore brings the version back as it was.
//
// A version a remote stored leaves the lists with its last cached file, and the next fetch brings it back. The format's row stays: it is
// the version's passed check (R-TF-016), and what the remote holds is read from the live files beside it.
func (f Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Remote {
		return cachedversions.Settle(ctx, e, f.Classify)
	}
	if e.Repo.Class != formats.Local {
		return nil
	}
	groups := archivesOf(e.Items)
	if len(groups) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	by := e.Actor
	if by == "" {
		by = nobody
	}
	purge := e.Reason != "trash"
	for _, name := range sortedKeys(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		for _, r := range groups[name] {
			for _, id := range r.versions {
				if err := e.Packages.TrashOrDeleteVersion(ctx, id, purge); err != nil {
					return err
				}
			}
			t := rows.Tombstone{Name: name, Version: r.version, Kind: r.kind, SHA256: sum32(r.item.SHA256), DeletedBy: by}
			if err := st.RemoveVersion(ctx, tx, e.Repo.ID, t, purge); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRestored runs in the transaction that restored items from the trash (R-TF-011, storage.md R-STOR-022): the restored archive
// brings its version back, so its tombstone goes and the version list names it again. The job terraform-resign passes over a provider
// version in the trash and a promotion takes every signature but its signer's (Q-TF-59): the restore signs the version with the keys
// that sign now, as a copy signs (signRestored), so its download answer names the primary key at once (R-TF-021). A provider version it
// cannot sign queues the repository's reindex instead, whose run signs it. A backup's replay holds no key ring: it signs nothing and
// queues the reindex for every provider version it restores (ha-and-helm.md Q-HA-587).
func (f Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local {
		return nil
	}
	groups := archivesOf(e.Items)
	if len(groups) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	// The replay of a backup opens no key: the reindex, which the first replica's worker runs, signs what it restores (Q-HA-587).
	sign, unproven := st.CanSign(), false
	for _, name := range sortedKeys(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		var live []formats.VersionRow
		for _, r := range groups[name] {
			if err := st.ClearTombstone(ctx, tx, e.Repo.ID, name, r.version); err != nil {
				return err
			}
			if r.kind != rows.KindProvider {
				continue
			}
			if !sign {
				unproven = true
				continue
			}
			if live == nil {
				if live, err = e.Packages.Versions(ctx, pkg); err != nil {
					return err
				}
			}
			signed, err := signRestored(ctx, tx, st, e.Repo.ID, name, r.version, live)
			if err != nil {
				return err
			}
			unproven = unproven || !signed
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	if !unproven {
		return nil
	}
	return st.QueueReindex(ctx, tx, e.Repo.ID)
}

// signRestored signs the restored provider version ver of name with the keys that sign now, in the restore's transaction (R-TF-021,
// Q-TF-59): its SHA256SUMS is rendered from the zips' digests its attributes name and must be what the live files hold (provenSums),
// and every signature but its signer's is stored, one the version has staying as it is. Nothing is read from the blobs. It reports
// false, signing nothing, for a version its live files do not prove and when the keys changed since the signing: the reindex takes it.
func signRestored(ctx context.Context, tx formats.Tx, st Store, repoID int64, name, ver string, live []formats.VersionRow) (bool, error) {
	var a providerAttributes
	ok := false
	for _, v := range live {
		if v.Version == ver {
			a, ok = providerAttributesOf(v.Attributes)
		}
	}
	pr, isProvider := SplitProvider(name)
	if !ok || !isProvider {
		return false, nil
	}
	paths := []string{ProviderFilePath(name, ver, pr.Release(ver).SumsName())}
	for _, p := range a.Platforms {
		paths = append(paths, ProviderFilePath(name, ver, p.File))
	}
	digests, err := st.LiveDigests(ctx, tx, repoID, paths)
	if err != nil {
		return false, err
	}
	rendered, fault := provenSums(name, ver, a, digests)
	if fault != "" {
		return false, nil
	}
	sigs, err := st.Sign(ctx, repoID, rendered)
	if err != nil {
		return false, err
	}
	if err := st.PutSignatures(ctx, tx, repoID, name, ver, sigs, a.SignedBy); err != nil {
		if errs.KindOf(err) == errs.Conflict {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
