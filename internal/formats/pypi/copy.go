package pypi

import (
	"context"
	"encoding/json"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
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
// of a remote, the closure first renews the project's page when it is past its period and fetches the core metadata of each wheel the
// remote has not stored, as background requests of the remote (Q-PYPI-61, Q-PYPI-62, ADR-580); one it cannot have is not named, and the
// target's page then announces none. A page still past its period then refuses each distribution file with pypi_page_stale: the upstream's
// yank is not known (Q-PYPI-64). A release keeps its name and version, which stand in its files' names
// and metadata: the descriptor states no CopyRenames, and the platform refuses a rename before it asks (422 rename_not_supported,
// Q-STOR-771).
func (f *Format) VersionClosure(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, v formats.CopyVersion) ([]formats.ClosureItem, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	all, err := st.ProjectFiles(ctx, nil, repo.ID, v.Package)
	if err != nil {
		return nil, err
	}
	var out []formats.ClosureItem
	var companions, wheels, files []string
	for _, r := range all {
		if r.Version != v.Version {
			continue
		}
		p := FilePath(r.Project, r.Filename)
		out = append(out, formats.ClosureItem{Source: p, Target: p})
		files = append(files, r.Filename)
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
		r, err := f.renewRemote(ctx, st, repo.ID, v.Package, missing)
		if err != nil {
			return nil, err
		}
		if !r.current {
			return staleClosure(out, v, r), nil
		}
		if r.fetched {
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
	if repo.Class == catalog.Remote {
		out[0].Read = readYank(ctx, st, repo.ID, v.Package, files...)
	}
	return out, nil
}

// closureFetchTimeout bounds what a copy out of a remote asks its upstream (Q-PYPI-62): a page and a core metadata of a few KB per wheel,
// which a release of fifty platform wheels fetches in seconds; what is not fetched by then is not named.
const closureFetchTimeout = 30 * time.Second

// renewer is the capability of a remote's background upstream the closure renews the project's page through (Q-PYPI-7170): found is false
// where the upstream answered that it has no such page, and err says why the page was not renewed, also where a client would be served the
// stored one. The error is the platform's: under the refusal as its cause, it tells the copy's caller whose failure it was.
type renewer interface {
	Renew(ctx context.Context, path, variant string) (found bool, err error)
}

// renewal is what renewRemote found: whether the yank of the stored page can be taken, whether a core metadata was stored, and of a page
// that is not current whether the remote stores one and why it was not renewed.
type renewal struct {
	current, fetched, stored bool
	failed                   error
}

// renewRemote renews a remote's page of project through the remote engine when it is past its period, so that the copy reads the
// upstream's yank as it stands (Q-PYPI-61), and fetches the core metadata at each path of missing, held to the page's digest as a
// client's read is (BeforeArtifact, Q-PYPI-62). The requests are background requests of the remote: its egress rules, its offline switch
// and its background share apply, and together they end after the format's bound (30 s). A page within its period is read as a client's
// read takes it, without a request (Q-PYPI-61's option (a)).
//
// The page is current when it is within its period or deleted upstream, or when it was validated during the renewal; a page the upstream
// does not list (no stored page, the upstream's 404) yanks nothing and is current as well. A page that could not be renewed is not
// current (Q-PYPI-64): the caller refuses the copy, since a yank the upstream set since would be missing, and nothing more is fetched for
// it. A failed core metadata costs the copy nothing but the core metadata. An error is the operation's: the copy was given up, or this
// process cannot ask the remote's upstream.
func (f *Format) renewRemote(ctx context.Context, st Store, repoID int64, project string, missing []string) (renewal, error) {
	path := pagePath(project).Path
	before, err := st.StoredPageState(ctx, repoID, path)
	if err != nil || (before.Current && len(missing) == 0) {
		return renewal{current: before.Current}, err
	}
	bound := f.closureFetch
	if bound <= 0 {
		bound = closureFetchTimeout
	}
	fctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	up, err := st.BackgroundUpstream(fctx, repoID)
	if before.Current {
		return renewal{current: true, fetched: err == nil && fetchMetadata(fctx, up, missing)}, nil
	}
	if err != nil {
		return renewal{}, err
	}
	r, ok := up.(renewer)
	if !ok {
		return renewal{}, errs.E(errs.Internal, errs.CodeInternal, "The upstream of a PyPI copy cannot renew a page.")
	}
	found, failed := r.Renew(fctx, path, "")
	if err := ctx.Err(); err != nil {
		return renewal{}, err
	}
	after, err := st.StoredPageState(ctx, repoID, path)
	if err != nil {
		return renewal{}, err
	}
	unlisted := failed == nil && !found
	if after.Current || (after.Stored && after.ValidatedAt.After(before.ValidatedAt)) || (!after.Stored && unlisted) {
		return renewal{current: true, fetched: fetchMetadata(fctx, up, missing)}, nil
	}
	return renewal{stored: after.Stored, failed: failed}, nil
}

// fetchMetadata asks a remote's upstream for each core metadata of missing until ctx ends; true when one was stored.
func fetchMetadata(ctx context.Context, up discover.Upstream, missing []string) (fetched bool) {
	for _, p := range missing {
		if ctx.Err() != nil {
			break
		}
		if _, found, err := up.Artifact(ctx, p, 0); err == nil && found {
			fetched = true
		}
	}
	return fetched
}

// staleClosure refuses each distribution file of a release whose remote page is past its period and was not renewed (Q-PYPI-64): the
// platform reports the version refused with pypi_page_stale and copies nothing of it. The refusal says what the copy lacks and names nobody:
// why, and whether another copy can help, is the platform's to say from r.failed (Q-PYPI-7170).
func staleClosure(dists []formats.ClosureItem, v formats.CopyVersion, r renewal) []formats.ClosureItem {
	lacks := "The remote stores no page of " + v.Package + " and could not fetch it, so whether " + v.Version + " was yanked is not known."
	if r.stored {
		lacks = "The remote's stored page of " + v.Package + " is past its period and could not be renewed, so whether " + v.Version +
			" was yanked since is not known."
	}
	for i := range dists {
		dists[i].Refusal = errs.E(errs.Conflict, errs.CodePyPIPageStale, lacks, errs.WithCause(r.failed))
	}
	return dists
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
//     Q-PYPI-5); the same bytes take a deleted name again; so is a companion with other bytes of a file the target holds, while one the
//     held file has none of is named at it (nameCompanions, Q-STOR-862);
//   - the package ownership of R-AUTHZ-018 for the caller and, for the project's first version, the auto claim (Q-STOR-762); of a copy
//     that brings only companions of held files the host decides it (Q-STOR-861);
//   - a new version takes the source's display version, facts and lead, and the source's yank, out of a remote the upstream's
//     (Q-PYPI-61); a version the target holds takes the files it lacks and keeps its own yank (Q-PYPI-59); the same files again, which
//     bring nothing new, change nothing;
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
	if err := keptCompanions(e.Items, dists); err != nil {
		return err
	}
	gained, err := nameCompanions(ctx, tx, st, e.Items, dists)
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
		if !gained {
			return nil // the same files again
		}
		// The page announces a companion more: no file was published, and what is read by the revision is read anew.
		_, _, err := e.Packages.BumpRevision(ctx, pkg)
		return err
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
// not read the wheel). A unit without a file, and a file the source holds no live row of, refuse the copy: the upload and a remote's fill
// write the row in the transaction that stores the file (R-PYPI-009, R-PYPI-013), so nothing writes a missing one later.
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
			return nil, errs.E(errs.Conflict, errs.CodeConflict, name+" is not described in the source; it is not copied.")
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

// keptCompanions refuses a companion (a wheel's core metadata, a file's provenance) that replaced the one of a file the target held
// before the copy: pip resolves from it, and an upload cannot exchange it either.
func keptCompanions(items []formats.CopiedItem, dists []copiedDist) error {
	held := make(map[string]bool, len(dists))
	for _, d := range dists {
		held[d.it.Target.Path] = d.it.Unchanged
	}
	for _, it := range items {
		if file, _, ok := companionOf(it.Target.Path); ok && it.Replaced != nil && held[file] {
			return fileExists(pathBase(it.Target.Path), rows.StateLive)
		}
	}
	return nil
}

// nameCompanions writes the digest of each companion the copy stored beside a file the target held, and which the target lacked, into the
// file's row, from which the project's page announces it (R-PYPI-012, storage.md Q-STOR-862). A row that names another companion keeps it, and
// the copy is refused. gained says that a row was written.
func nameCompanions(ctx context.Context, tx formats.Tx, st Store, items []formats.CopiedItem, dists []copiedDist) (gained bool, err error) {
	brought := map[string]bool{}
	for _, it := range items {
		if _, _, ok := companionOf(it.Target.Path); ok && !it.Unchanged && it.Replaced == nil {
			brought[it.Target.Path] = true
		}
	}
	for _, d := range dists {
		if !d.it.Unchanged {
			continue
		}
		row := d.row // its companions are the copy's (copiedDists)
		if !brought[MetadataPath(row.Project, d.filename)] {
			row.CoreMetadata = nil
		}
		if !brought[ProvenancePath(row.Project, d.filename)] {
			row.Provenance = nil
		}
		if row.CoreMetadata == nil && row.Provenance == nil {
			continue
		}
		named, err := st.SetCompanions(ctx, tx, row)
		if err != nil {
			return false, err
		}
		if !named {
			return false, fileExists(d.filename, rows.StateLive)
		}
		gained = true
	}
	return gained, nil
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
	return claim, copyYank(ctx, tx, st, e, id)
}

// copyYank yanks the target's new version as the source's is yanked, with its reason (R-PYPI-012, Q-PYPI-59): a local source's yank is
// its version's row, a remote's its upstream's (sourceYank).
func copyYank(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, id formats.VersionID) error {
	reason, yanked, err := sourceYank(ctx, tx, st, e)
	if err != nil || !yanked {
		return err
	}
	_, err = st.SetYank(ctx, tx, rows.YankChange{
		RepoID: e.Target.ID, VersionID: int64(id), RepoKey: e.Target.Name.String(), Project: e.TargetPackage, Version: e.TargetVersion,
		Yanked: true, Reason: reason, Actor: e.Actor,
	})
	return err
}

// sourceYank reads the yank of the copied release in the source. A local repository's is the row of its version. A remote's is the
// upstream's, which the closure read from the project page the remote stores, once it had renewed it (Q-PYPI-61, readYank): the copy's
// transaction compares the page's digest alone, and a page replaced since has the copy planned again. The remote's row records the same at
// each fill (Q-PYPI-63) but may predate the renewal. The release is yanked when a file the copy takes is listed yanked, with the first reason such a
// file names (heldYanks): pypi.org yanks a release whole, and a broken file stays one pip skips. A page that is not stored, or that no
// longer lists the files, yanks nothing.
func sourceYank(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent) (reason string, yanked bool, err error) {
	if e.Source.Class == catalog.Remote {
		var read formats.DocumentRead[pageYank]
		for _, it := range e.Items {
			if r, ok := it.Read.(formats.DocumentRead[pageYank]); ok {
				read = r
			}
		}
		y, err := read.Of(st.PageDigest(ctx, tx, e.Source.ID, pagePath(e.Package).Path))
		return y.reason, y.yanked, err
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
