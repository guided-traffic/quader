package pypi

import (
	"context"
	"encoding/json"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
)

// The copy of a release to another repository (formats/pypi.md R-PYPI-012, storage.md R-STOR-019, R-STOR-119): VersionClosure names a
// version's files with the companions the source holds beside them, OnItemsCopied writes the target's rows once the platform linked
// those items to the source's blobs. No byte is read: the target's rows are the source's, and its pages are computed from them.

var (
	_ formats.VersionCopier = (*Format)(nil)
	_ formats.ItemsCopier   = (*Format)(nil)
)

// VersionClosure implements formats.VersionCopier (R-PYPI-012, Q-PYPI-58, ADR-494): the closure of a version is its distribution files,
// each with the companions the source holds beside it, a wheel's core metadata (R-PYPI-008) and a file's provenance (R-PYPI-027), every
// one at its own path. The companions are items no version links, so the items of the version's row alone would leave them behind. Out
// of a remote, the closure first renews the project's page and fetches the core metadata of each wheel the remote has not stored, as
// background requests of the remote (Q-PYPI-61, Q-PYPI-62, ADR-580); one it cannot have is not named, and the target's page then
// announces none. A release keeps its name and version, which stand in its files' names and metadata: the descriptor states no
// CopyRenames, and the platform refuses a rename before it asks (422 rename_not_supported, Q-STOR-771).
func (f *Format) VersionClosure(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, v formats.CopyVersion) ([]formats.ClosureItem, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	all, err := st.ProjectFiles(ctx, repo.ID, v.Package)
	if err != nil {
		return nil, err
	}
	var out []formats.ClosureItem
	var companions, wheels []string
	for _, r := range all {
		if r.Version != v.Version {
			continue
		}
		p := FilePath(r.Project, r.Filename)
		out = append(out, formats.ClosureItem{Source: p, Target: p})
		companions = append(companions, MetadataPath(r.Project, r.Filename), ProvenancePath(r.Project, r.Filename))
		if r.Kind == rows.KindWheel {
			wheels = append(wheels, MetadataPath(r.Project, r.Filename))
		}
	}
	if len(out) == 0 {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no file of version "+v.Version+" of "+v.Package+".")
	}
	held, err := st.HeldItems(ctx, repo.ID, companions)
	if err != nil {
		return nil, err
	}
	if repo.Class == catalog.Remote {
		var missing []string
		for _, w := range wheels {
			if !held[w] {
				missing = append(missing, w)
			}
		}
		if renewRemote(ctx, st, repo.ID, v.Package, missing) {
			if held, err = st.HeldItems(ctx, repo.ID, companions); err != nil {
				return nil, err
			}
		}
	}
	for _, c := range companions {
		if held[c] {
			out = append(out, formats.ClosureItem{Source: c, Target: c})
		}
	}
	return out, nil
}

// closureFetchTimeout bounds what a copy out of a remote asks its upstream (Q-PYPI-62): a page and a core metadata of a few KB per wheel,
// which a release of fifty platform wheels fetches in seconds; what is not fetched by then is not named.
const closureFetchTimeout = 30 * time.Second

// renewRemote renews a remote's page of project through the engine's freshness, so that the copy reads the upstream's yank as it stands
// (Q-PYPI-61), and fetches the core metadata at each path of missing, held to the page's digest as a client's read is (BeforeArtifact,
// Q-PYPI-62). The requests are background requests of the remote: its egress rules, its offline switch and its background share apply.
// A failure costs the copy nothing but what it would have fetched; fetched reports that a core metadata was stored.
func renewRemote(ctx context.Context, st Store, repoID int64, project string, missing []string) (fetched bool) {
	ctx, cancel := context.WithTimeout(ctx, closureFetchTimeout)
	defer cancel()
	up, err := st.BackgroundUpstream(ctx, repoID)
	if err != nil || up == nil {
		return false
	}
	_, _, _ = up.Document(ctx, pagePath(project).Path, "") //nolint:errcheck // a page that cannot be renewed leaves the stored one
	for _, p := range missing {
		if _, found, err := up.Artifact(ctx, p, 0); err == nil && found {
			fetched = true
		}
		if ctx.Err() != nil {
			break
		}
	}
	return fetched
}

// copiedDist is a distribution file of a copied version: the item, its file name and the row the target records for it.
type copiedDist struct {
	it       formats.CopiedItem
	filename string
	row      rows.File
}

// OnItemsCopied implements formats.ItemsCopier (R-PYPI-012, storage.md R-STOR-019): a release copied into a local PyPI repository is
// stored there as an upload of the same files stores it, in the copy's transaction. The platform has linked the files and their
// companions to the source's blobs; the copier decides what an upload decides:
//
//   - a file name the target holds or held with other bytes is refused with pypi_file_exists, a holder of overwrite included (R-PYPI-010,
//     Q-PYPI-5); the same bytes take a deleted name again;
//   - the package ownership of R-AUTHZ-018 for the caller and, for the project's first version, the auto claim (Q-STOR-762);
//   - a new version takes the source's display version, facts and lead, and the source's yank, out of a remote the upstream's
//     (Q-PYPI-61); a version the target holds takes the files it lacks and keeps its own yank (Q-PYPI-59); the same files again change
//     nothing;
//   - each new file's row, the source's with the digest of a companion the copy brought (Q-PYPI-58), and package.published with the
//     source repository.
//
// The simple index and its JSON form are computed from the rows at each read (R-PYPI-006): nothing else is written. A copy leaves the
// source as it was; a move's removal leaves the source's tombstones, and its companions go with their files (R-PYPI-010, R-PYPI-008).
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	dists, err := copiedDists(ctx, tx, st, e)
	if err != nil {
		return err
	}
	display := e.SourcePackage.DisplayName
	if display == "" {
		display = e.TargetPackage
	}
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, e.TargetPackage, display)
	if err != nil {
		return err
	}
	fresh, err := freshDists(ctx, tx, st, e.Target.ID, dists)
	if err != nil {
		return err
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	cur := -1
	for i := range live {
		if live[i].Version == e.TargetVersion {
			cur = i
		}
	}
	if cur >= 0 && len(fresh) == 0 {
		return nil // the same files again
	}
	target := formats.Target{Package: e.TargetPackage, Version: e.TargetVersion, Path: dists[0].it.Target.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := e.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return err
	}
	claim := ""
	if cur >= 0 {
		err = joinCopied(ctx, e, live[cur], fresh)
	} else {
		claim, err = insertCopied(ctx, tx, st, e, pkg, dists, len(live) == 0)
	}
	if err != nil {
		return err
	}
	return recordCopied(ctx, tx, st, e, pkg, fresh, claim)
}

// copiedDists reads the unit's distribution files with the source's rows; the companions among the items set the digests the target's
// rows name, each its own item's (a core metadata a remote fetched for the copy has no digest on the source's row when the fill could
// not read the wheel). A unit without a file, and a file the source describes no row of, refuse the copy.
func copiedDists(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent) ([]copiedDist, error) {
	brought := map[string]*[32]byte{}
	for _, it := range e.Items {
		if _, _, ok := companionOf(it.Target.Path); ok {
			sum := sum32(it.SHA256)
			brought[it.Target.Path] = &sum
		}
	}
	var out []copiedDist
	for _, it := range e.Items {
		d, ok := fileOf(it.Target.Path)
		if !ok {
			continue
		}
		if d.Project != e.TargetPackage || d.Version.Canonical() != e.TargetVersion {
			return nil, errs.E(errs.Conflict, errs.CodeConflict, it.Target.Path+" is no file of "+e.TargetPackage+" "+e.TargetVersion+"; the version is not copied.")
		}
		name := pathBase(it.Target.Path)
		src, found, err := st.File(ctx, tx, e.Source.ID, d.Project, name)
		if err != nil {
			return nil, err
		}
		if !found || src.State != rows.StateLive {
			return nil, errs.E(errs.Conflict, errs.CodeConflict, name+" is not described in the source yet; try again in a moment.")
		}
		row := src
		row.RepoID, row.State, row.SHA256 = e.Target.ID, rows.StateLive, sum32(it.SHA256)
		row.CoreMetadata, row.Provenance = brought[MetadataPath(d.Project, name)], brought[ProvenancePath(d.Project, name)]
		out = append(out, copiedDist{it: it, filename: name, row: row})
	}
	if len(out) == 0 {
		return nil, errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" has no distribution file in the source; it is not copied.")
	}
	return out, nil
}

// freshDists are the files the target did not hold: each finds its name free or its own tombstone (R-PYPI-010). A name whose row holds
// other bytes is refused, live (an overwrite by a copy), in the trash or deleted.
func freshDists(ctx context.Context, tx formats.Tx, st Store, repoID int64, dists []copiedDist) ([]copiedDist, error) {
	var out []copiedDist
	for _, d := range dists {
		if d.it.Unchanged {
			continue
		}
		held, found, err := st.File(ctx, tx, repoID, d.row.Project, d.filename)
		if err != nil {
			return nil, err
		}
		if found && held.SHA256 != d.row.SHA256 {
			return nil, fileExists(d.filename, held.State)
		}
		out = append(out, d)
	}
	return out, nil
}

// insertCopied writes the version of a release the target does not hold, as an upload's first file writes it: the source's display
// version, facts and lead, the rows of its runtime and dependencies, its other files linked, and the source's yank (Q-PYPI-59). It returns
// the outcome of the project's auto claim for its first version.
func insertCopied(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, pkg formats.PackageRef, dists []copiedDist, first bool) (string, error) {
	claim := ""
	if first {
		res, err := e.Packages.AutoClaim(ctx, e.TargetPackage)
		if err != nil {
			return "", err
		}
		claim = res.String()
	}
	lead := 0
	for i, d := range dists {
		if d.it.Source.ID == e.SourceVersion.LeadItem {
			lead = i
		}
	}
	display := e.SourceVersion.DisplayVersion
	if display == "" {
		display = e.TargetVersion
	}
	id, err := e.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: e.TargetVersion, DisplayVersion: display, LeadItem: &dists[lead].it.Target, Attributes: e.SourceVersion.Attributes, CreatedBy: e.Actor,
	})
	if err != nil {
		return "", err
	}
	var facts versionAttributes
	if len(e.SourceVersion.Attributes) > 0 {
		if err := json.Unmarshal(e.SourceVersion.Attributes, &facts); err != nil {
			return "", err
		}
	}
	if err := st.PutVersionFacts(ctx, tx, int64(id), facts.RequiresPython, facts.RequiresDist); err != nil {
		return "", err
	}
	for i, d := range dists {
		if i == lead {
			continue
		}
		if err := e.Packages.LinkItem(ctx, d.it.Target, id, false); err != nil {
			return "", err
		}
	}
	return claim, copyYank(ctx, tx, st, e, id, dists)
}

// copyYank yanks the target's new version as the source's is yanked, with its reason (R-PYPI-012, Q-PYPI-59): a local source's yank is
// its version's row, a remote's its upstream's (sourceYank).
func copyYank(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, id formats.VersionID, dists []copiedDist) error {
	reason, yanked, err := sourceYank(ctx, tx, st, e, dists)
	if err != nil || !yanked {
		return err
	}
	_, err = st.SetYank(ctx, tx, rows.YankChange{
		VersionID: int64(id), RepoKey: e.Target.Name.String(), Project: e.TargetPackage, Version: e.TargetVersion,
		Yanked: true, Reason: reason, Actor: e.Actor,
	})
	return err
}

// sourceYank reads the yank of the copied release in the source. A local repository's is the row of its version. A remote keeps no
// row of one, since no yank is set on a remote (api-and-ui.md R-API-085): its yank is the upstream's, which the project page it stores
// says and which the closure renewed (Q-PYPI-61). The release is yanked when a file the copy takes is listed yanked, with the first
// reason such a file names: pypi.org yanks a release whole, and a broken file stays one pip skips. A page that is not stored, or that
// no longer lists the files, yanks nothing.
func sourceYank(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, dists []copiedDist) (reason string, yanked bool, err error) {
	if e.Source.Class == catalog.Remote {
		doc, found, err := st.StoredPage(ctx, tx, e.Source.ID, pagePath(e.Package).Path, MaxDocumentBytes)
		if err != nil || !found {
			return "", false, err
		}
		reason, yanked = pageYank(doc, dists)
		return reason, yanked, nil
	}
	if e.SourceVersion.ID == 0 {
		return "", false, nil
	}
	ys, err := st.Yanks(ctx, []int64{int64(e.SourceVersion.ID)})
	if err != nil {
		return "", false, err
	}
	reason, yanked = ys[int64(e.SourceVersion.ID)]
	return reason, yanked, nil
}

// pageYank reads the yank a stored upstream page gives the copied files (Q-PYPI-61). The page was read when it was stored (PrepareFill);
// one that no longer reads yanks nothing.
func pageYank(doc []byte, dists []copiedDist) (reason string, yanked bool) {
	pg, _, err := index.Parse(doc)
	if err != nil {
		return "", false
	}
	copied := make(map[string]bool, len(dists))
	for _, d := range dists {
		copied[d.filename] = true
	}
	for _, f := range pg.Files {
		if !copied[f.Filename] || !f.Yanked {
			continue
		}
		if !yanked || reason == "" {
			reason = f.YankReason
		}
		yanked = true
	}
	return reason, yanked
}

// joinCopied links the files the target lacked to its version v, as an upload of each joins it: the first leads a version that has no
// lead (R-PYPI-010: a version is open for files).
func joinCopied(ctx context.Context, e formats.CopyEvent, v formats.VersionRow, fresh []copiedDist) error {
	lead := v.LeadItem == 0
	for _, d := range fresh {
		if err := e.Packages.LinkItem(ctx, d.it.Target, v.ID, lead); err != nil {
			return err
		}
		lead = false
	}
	return nil
}

// recordCopied writes the rows of the new files, raises the package's revision, and records package.published of each file with the
// source repository, the first one with the auto claim's outcome.
func recordCopied(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, pkg formats.PackageRef, fresh []copiedDist, claim string) error {
	for _, d := range fresh {
		if err := st.PutFile(ctx, tx, d.row); err != nil {
			return err
		}
	}
	if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
		return err
	}
	for i, d := range fresh {
		pub := rows.Published{
			RepoKey: e.Target.Name.String(), Project: e.TargetPackage, Version: e.TargetVersion, Path: d.it.Target.Path,
			SHA256: d.row.SHA256, Size: d.it.Size, Actor: e.Actor, CopiedFrom: e.Source.Name.String(),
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
