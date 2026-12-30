package helm

import (
	"context"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/names"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
)

// upload travels from the upload through the item store to OnCommit as the payload of the archive's commit.
type upload struct {
	in            *incoming
	repoKey       string
	shadowing     shadowing
	shadowSkipped bool
}

var (
	_ formats.ItemsRestorer  = (*Format)(nil)
	_ formats.PackagesLocker = (*Format)(nil)
)

// OnCommit runs in the transaction that wrote an item (R-HELM-006, R-HELM-009, R-HELM-010). The archive of an upload takes the package
// row lock and then the repository's revision row, raising the revision, so that the checks after it run alone among the repository's
// commits: the version once and the name's case (another upload may have taken either meanwhile). It creates the version (claiming the
// chart for its first one), sets the archive's properties and records the version's row and package.published. A provenance file joins
// its version (commitProv, R-HELM-023). A file a remote stored is recorded by commitFill (R-HELM-013). Anything else is refused: an
// archive enters a Helm repository through its upload, the deploy through /files/ included (R-HELM-011), or a copy, which writes its rows
// in OnItemsCopied (copy.go, R-HELM-012); an archive that reached it any other way would be one the index does not list.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	switch p := c.Payload.(type) {
	case *upload:
		return f.commitArchive(ctx, tx, c, p)
	case *provCommit:
		return f.commitProv(ctx, tx, c, p)
	}
	if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
		return f.commitFill(ctx, tx, c)
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"A chart archive reaches a Helm repository through its upload API, a deploy through /files/ or a copy of its version; a write of "+
			"another kind is not accepted.")
}

func (f *Format) commitArchive(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *upload) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	in := p.in
	// The package row lock first and the revision row last, in every hook: no two transactions wait on each other in a circle.
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, in.name(), in.name())
	if err != nil {
		return err
	}
	rev, err := st.RaiseRevision(ctx, tx, c.Repo.ID)
	if err != nil {
		return err
	}
	if err := admissible(ctx, st, tx, c.Repo.ID, in.name(), in.version(), in.sp.Digests().SHA256); err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	claim, first, err := f.newVersion(ctx, tx, c, p, pkg, live)
	if err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, properties(in.meta)); err != nil {
		return err
	}
	sum := sum32(c.Digests.SHA256)
	row := rows.Version{
		RepoID: c.Repo.ID, Name: in.name(), Folded: names.Fold(in.name()), Version: in.version(), Display: in.display(),
		SHA256: sum, Size: c.Size, Chart: in.facts, State: rows.StateLive, UploadedAt: rev.ChangedAt, Files: in.files,
	}
	if err := st.PutVersion(ctx, tx, row); err != nil {
		return err
	}
	pub := rows.Published{
		RepoKey: p.repoKey, Name: in.name(), Version: in.version(), Path: c.Path.Path, SHA256: sum, Size: c.Size, Actor: c.Actor,
	}
	if first {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, p.shadowing.undetermined, p.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}

// newVersion creates the version with the archive as its lead (R-HELM-010: one archive per version), named as its Chart.yaml writes it
// (DisplayVersion), with the chart's facts as its attributes (R-HELM-005) and the rows of the runtime and the dependencies they declare
// (R-HELM-022); the claim runs for it, and the namespace auto claim for the chart's first own version (R-REPO-023).
func (f *Format) newVersion(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *upload, pkg formats.PackageRef, live []formats.VersionRow) (claim string, ownFirst bool, err error) {
	in := p.in
	for _, v := range live {
		if v.Version == in.version() {
			return "", false, errs.E(errs.Conflict, errs.CodeHelmVersionExists,
				in.name()+" "+in.display()+" is published; a published chart version is never replaced. Publish a new version.")
		}
	}
	first := len(live) == 0
	ownFirst = formats.OwnVersions(live) == 0
	if ownFirst && p.shadowSkipped {
		// The last own version went away between the shadowing check and this commit: the upload gives the repository its first version of
		// the chart, and R-REPO-048 has not been asked. The client retries, and the check then runs.
		return "", false, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			in.name()+" lost its last version while this upload ran; try again.", errs.WithRetryAfter(time.Second))
	}
	target := formats.Target{Package: in.name(), Version: in.version(), Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return "", false, err
	}
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, in.name())
		if err != nil {
			return "", false, err
		}
		claim = res.String()
	}
	id, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: in.version(), DisplayVersion: in.display(), LeadItem: &c.Item, Attributes: in.facts, CreatedBy: c.Actor,
	})
	if err != nil {
		return "", false, err
	}
	// The runtime and the dependencies the version declares, from the same facts the task describe reads again (R-HELM-022).
	st, err := portOf(c.Data)
	if err != nil {
		return "", false, err
	}
	return claim, ownFirst, st.PutVersionFacts(ctx, tx, int64(id), in.facts)
}

// removedArchive is a chart archive among the items of a removal or a restore.
type removedArchive struct {
	archive
	versionID formats.VersionID
}

// archivesOf picks the chart archives of an event's items, by chart; a provenance file and any other item are no archive.
func archivesOf(items []formats.RemovedItem) map[string][]removedArchive {
	out := map[string][]removedArchive{}
	for _, it := range items {
		if a, ok := archiveOf(it.Item.Path); ok {
			out[a.name] = append(out[a.name], removedArchive{archive: a, versionID: it.Version})
		}
	}
	return out
}

// LockPackages implements formats.PackagesLocker (R-HELM-012): an act of several charts holds the package rows of all of them, in name
// order, before its first hook raises the repository's revision. An act of one chart has no order to keep. A remote is left out: a fill
// asks for the package row while it holds the item's, so there the item rows come first.
func (f *Format) LockPackages(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	if repo.Class != formats.Local {
		return nil
	}
	var names []string
	for _, p := range paths {
		if a, ok := archiveOf(p); ok {
			names = append(names, a.name)
		}
	}
	slices.Sort(names)
	if names = slices.Compact(names); len(names) < 2 {
		return nil
	}
	for _, n := range names {
		if _, _, err := w.EnsureLocked(ctx, repo, n, n); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed archives of a local repository (R-HELM-010, R-HELM-012): the delete of an archive,
// a version or a chart through the items API, the package API or /files/, a move out of the repository, the purge of the trash. A
// removed archive's row becomes the tombstone of its version, which keeps the archive's digest (or goes to the trash with it), its
// version goes with it, and the repository's revision is raised so that the index drops it. The archive takes its provenance file into
// the same removal, whatever its reason (ItemsEvent.Cascade, R-HELM-012, storage.md Q-STOR-744): a trashed archive's `.prov` is trashed
// with it and restored with it. A provenance file removed alone takes nothing. A remote's cached archive is removed the same way
// (R-HELM-013): its index lists the version from the upstream's entry again, and the tombstone binds nothing, since a fill is no upload.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local && e.Repo.Class != formats.Remote {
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
	state, permanent := rows.StateDeleted, e.Reason != "trash"
	if !permanent {
		state = rows.StateTrashed
	}
	var provs []string
	for _, name := range sortedNames(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		for _, r := range groups[name] {
			provs = append(provs, dirCharts+"/"+r.name+"/"+r.file+suffixProvenance)
			found, err := st.RemoveVersion(ctx, tx, e.Repo.ID, r.name, canonical(r.version), state)
			if err != nil {
				return err
			}
			if found && r.versionID != 0 {
				if err := e.Packages.TrashOrDeleteVersion(ctx, r.versionID, permanent); err != nil {
					return err
				}
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	if _, err := st.RaiseRevision(ctx, tx, e.Repo.ID); err != nil {
		return err
	}
	if len(provs) == 0 {
		return nil
	}
	return e.Cascade(ctx, provs...)
}

// OnItemsRestored runs in the transaction that restored items from the trash (R-HELM-012, storage.md R-STOR-022): a restored archive's
// row is live again and the repository's revision is raised, so that the index lists it; a remote's as a local's.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local && e.Repo.Class != formats.Remote {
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
	for _, name := range sortedNames(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		for _, r := range groups[name] {
			if _, err := st.RestoreVersion(ctx, tx, e.Repo.ID, r.name, canonical(r.version)); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	_, err = st.RaiseRevision(ctx, tx, e.Repo.ID)
	return err
}

func sortedNames(m map[string][]removedArchive) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func sum32(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}
