package deb

import (
	"context"
	"maps"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// OnCommit runs in the transaction that wrote an item of a Debian repository (R-DEB-006, R-DEB-008).
//
// The package file committed by the upload route creates the package row if absent, takes the row lock, claims the name, links the
// file to the version (a file of another architecture joins the version a sibling created, R-STOR-039), raises the revision and
// records the format's rows: the file, its coordinates and the raise of change_seq of its suites. Anything else is refused: a Debian
// repository holds the package files that the upload route created, on their canonical pool paths, and a file that reached it any
// other way would be one no index lists (R-DEB-001, raw deploys answer 409). A remote repository's cache holds what its upstream serves
// and owns no row here.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	// A file a remote repository fetched is its upstream's, stored as it is: its parsed index rows are the format's rows for it
	// (R-DEB-023), and no row of the local class belongs to a cache. A package file it fetched is listed as a version of its package
	// (commitFill).
	if c.Repo.Class == formats.Remote {
		if c.Origin == formats.OriginFill {
			if analyzeRemote(c.Path.Path).kind == rkByHash {
				return byHashFilled(ctx, tx, c)
			}
			return f.commitFill(ctx, tx, c)
		}
		return nil
	}
	if p, ok := c.Payload.(*uploadCommit); ok {
		return f.commitFile(ctx, tx, c, p)
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"A package file reaches a Debian repository through PUT upload/<file> with its distribution; a raw deploy is not accepted.")
}

// byHashFilled enqueues the parse of the Packages index of the directory a by-hash file belongs to (R-DEB-023): APT fetches every index
// by its hash when the release says Acquire-By-Hash (Debian's and Ubuntu's archives do), so a remote that parsed only the indexes fetched
// at their plain paths never had rows for an APT client: no digest for the pool files (R-DEB-022), and nothing for the upstream
// catalogue and a download ahead of a version to name (R-CUR-007, R-CUR-010; found by the leg deb's case of the curation, Q-CUR-162).
// The SHA-512 of an index is not stored, so the file is not matched by its digest: the directory's Packages is enqueued, and the job
// reads the index the current release names for it, by its SHA-256, and does nothing for one it parsed already or one the release does
// not list (Q-DEB-16, Q-DEB-36). A by-hash file of an i18n directory enqueues its English translation the same way, whose long
// descriptions the catalogue's search reads (Q-CUR-269); one of another directory (source, a Contents file's) enqueues nothing. A flat
// directory holds its indexes beside its release, so a by-hash file of its by-hash/ enqueues its Packages (Q-DEB-162).
func byHashFilled(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	st, err := storeOf(c.Data)
	if err != nil {
		return err
	}
	dir, rel, ok, err := releaseDirOf(ctx, st, c.Repo.ID, c.Path.Path)
	if err != nil || !ok {
		return err
	}
	if !strings.HasPrefix(dir, dirDists+"/") {
		if strings.HasPrefix(rel, DirByHash+"/") {
			return st.EnqueueParse(ctx, tx, c.Repo.ID, dir, "Packages")
		}
		return nil
	}
	indexDir, _, found := strings.Cut(rel, "/"+DirByHash+"/")
	switch {
	case found && strings.HasPrefix(path.Base(indexDir), "binary-"):
		return st.EnqueueParse(ctx, tx, c.Repo.ID, dir, indexDir+"/Packages")
	case found && path.Base(indexDir) == "i18n":
		// APT fetches Translation-en beside the Packages indexes; the job reads the one the release names and does nothing where it
		// names none (Q-CUR-269).
		return st.EnqueueParse(ctx, tx, c.Repo.ID, dir, indexDir+"/"+rows.TranslationName)
	}
	return nil
}

// commitFill records the package file a remote repository cached as a version of its package, so that the repository lists what was
// fetched through it as every other format does (R-API-081, Q-REPO-330): the package and version rows, with the file linked to the
// version, the first file of a version as its lead and the file of another architecture beside it. Which package and version a file
// is comes from its own control data, which the fill read (InspectFill), else from the remote's parsed index rows (R-DEB-022): the
// version row is the version the delivery rules hold the stored file to (R-DEB-036). A file neither names, a source package's file and
// an index file get no row. A file Quader's reader refused is marked, listed or not (markUnread). The row of deb_binaries the screens
// read, with the file's control paragraph, is written by the job the commit queues (R-DEB-037). A cached file gets no row of deb_coordinates and no raise of a suite: nothing builds an index of a
// remote. The suites and components its parsed index rows list it in are recorded beside it, so that a virtual repository that never
// listed the file lists it after the upstream dropped it (R-DEB-025, Q-DEB-13).
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if analyzeRemote(c.Path.Path).kind != rkContent {
		return nil
	}
	st, err := storeOf(c.Data)
	if err != nil {
		return err
	}
	e, found, err := st.EntryDigest(ctx, c.Repo.ID, c.Path.Path)
	if err != nil {
		return err
	}
	name, version, ok, err := fillIdentity(c, e, found)
	if err != nil {
		return err
	}
	if !ok {
		return markUnread(ctx, c)
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	linked := false
	for _, v := range live {
		if v.Version == version {
			if err := c.Packages.LinkItem(ctx, c.Item, v.ID, v.LeadItem == 0); err != nil {
				return err
			}
			linked = true
			break
		}
	}
	if !linked {
		if _, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: version, DisplayVersion: version, LeadItem: &c.Item}); err != nil {
			return err
		}
	}
	if err := markUnread(ctx, c); err != nil {
		return err
	}
	if _, _, err := c.Packages.BumpRevision(ctx, pkg); err != nil {
		return err
	}
	if err := st.RecordCoordinates(ctx, tx, c.Repo.ID, c.Item.ID); err != nil {
		return err
	}
	if c.Reread {
		// The row the job wrote for the file nobody could read goes, so that the job reads the file's own control paragraph (R-DEB-037).
		if err := st.ForgetCached(ctx, tx, c.Repo.ID, []int64{c.Item.ID}); err != nil {
			return err
		}
	}
	return st.QueueDescribe(ctx, tx, c.Repo.ID, name)
}

// removeCached takes the version of a cached package file out with its last file (R-API-081): a remote repository lists what it holds.
// While another architecture's file is stored the version stays, that file leads it where the lead went, and its relations are those of
// the files left (R-API-086). Which package the version belongs to is read from the version, as commitFill recorded it from the file's
// control data: the file's name may say none, or another (Q-DEB-17230). The row of each removed file's control paragraph goes with the
// file (R-DEB-037).
func (f *Format) removeCached(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if err := forgetCached(ctx, tx, e); err != nil {
		return err
	}
	removed := map[int64]bool{} // the versions of the removed files
	for _, it := range e.Items {
		if it.Version != 0 {
			removed[int64(it.Version)] = true
		}
	}
	if len(removed) == 0 {
		return nil
	}
	st, err := storeOf(e.Data)
	if err != nil {
		return err
	}
	packages, err := st.PackagesOfVersions(ctx, tx, e.Repo.ID, slices.Sorted(maps.Keys(removed)))
	if err != nil {
		return err
	}
	for _, name := range packages {
		if err := settleCached(ctx, tx, st, e, name, removed); err != nil {
			return err
		}
	}
	return nil
}

// settleCached takes out those of the versions of a package of a remote's cache that hold no file any more, and writes the relations of
// the others again.
func settleCached(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, name string, versions map[int64]bool) error {
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
	if err != nil {
		return err
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if !versions[int64(v.ID)] {
			continue
		}
		kept, err := e.Packages.KeepVersion(ctx, v.ID)
		if err != nil {
			return err
		}
		if kept {
			err = st.RewriteDependencies(ctx, tx, int64(v.ID))
		} else {
			err = e.Packages.TrashOrDeleteVersion(ctx, v.ID, true)
		}
		if err != nil {
			return err
		}
	}
	_, _, err = e.Packages.BumpRevision(ctx, pkg)
	return err
}

// forgetCached deletes the rows of the removed files of a remote's cache (R-DEB-037).
func forgetCached(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	st, err := storeOf(e.Data)
	if err != nil {
		return err
	}
	ids := make([]int64, 0, len(e.Items))
	for _, it := range e.Items {
		if analyzeRemote(it.Item.Path).kind == rkContent {
			ids = append(ids, it.Item.ID)
		}
	}
	return st.ForgetCached(ctx, tx, e.Repo.ID, ids)
}

func (f *Format) commitFile(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *uploadCommit) error {
	st, err := storeOf(c.Data)
	if err != nil {
		return err
	}
	in := p.in
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, in.name(), in.name())
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first, ownFirst := len(live) == 0, formats.OwnVersions(live) == 0
	if ownFirst && p.shadowSkipped {
		// The last own version went away between the shadowing check and this commit: the upload gives the repository its first version
		// of the name, and R-REPO-048 has not been asked. The client retries, and the check then runs.
		return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			in.name()+" lost its last version while this upload ran; try again.", errs.WithRetryAfter(time.Second))
	}
	if err := c.Packages.Claim(ctx, formats.Target{Package: in.name(), Version: in.version(), Path: in.path, Actions: []formats.Action{formats.ActionDeploy}},
		formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	var claim string
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, in.name())
		if err != nil {
			return err
		}
		claim = res.String()
	}
	var vid formats.VersionID
	for _, v := range live {
		if v.Version == in.version() {
			vid = v.ID
		}
	}
	if vid != 0 {
		err = c.Packages.LinkItem(ctx, c.Item, vid, false)
	} else {
		_, err = c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
			Version: in.version(), DisplayVersion: in.version(), LeadItem: &c.Item, CreatedBy: c.Actor,
		})
	}
	if err != nil {
		return err
	}
	if _, _, err := c.Packages.BumpRevision(ctx, pkg); err != nil {
		return err
	}
	res, err := st.RecordUpload(ctx, tx, rows.UploadInput{
		Binary: rows.Binary{
			ItemID: c.Item.ID, RepoID: c.Repo.ID, Path: c.Path.Path, SHA256: digestOf(c.Digests.SHA256), Size: c.Size, Package: in.name(), Version: in.version(), Architecture: in.architecture(),
			Source: in.pkg.Source, Control: controlText(in), Coordinates: p.coords,
		},
		Actor: c.Actor,
	})
	if err != nil {
		return err
	}
	p.result = res
	if res.Created {
		pub := rows.Published{
			RepoKey: c.Repo.Name.String(), Path: c.Path.Path, Package: in.name(), Version: in.version(), Size: c.Size, Actor: c.Actor, Claim: claim,
		}
		// The unit the file's own event names by its path, so that the audit log shows the upload as one row (R-OPS-056).
		if info := f.Classify(formats.Path{Path: c.Path.Path}); info.Package != "" && info.Version != "" {
			pub.Unit = info.Package + "@" + info.Version
		}
		copy(pub.SHA256[:], c.Digests.SHA256)
		if ownFirst {
			pub.ShadowUndetermined = p.shadow.Undetermined
			for _, x := range p.shadow.Shadowed {
				pub.Shadowed = append(pub.Shadowed, rows.ShadowPair{Virtual: x.Virtual, Remote: x.Remote})
			}
		}
		if err := st.RecordPublished(ctx, tx, pub); err != nil {
			return err
		}
	}
	return c.Packages.SetProperties(ctx, c.Item, properties(in.pkg, res.Coordinates))
}

func controlText(in *incoming) string {
	b, err := in.pkg.Control.Bytes()
	if err != nil {
		return "" // the paragraph was written once already when the package was read
	}
	return string(b)
}

var _ formats.RemovalLocker = (*Format)(nil)

// LockRemoval takes the package rows of the package files a removal or a restore takes, in name order, before the item store writes the
// rows of the files: an upload, a copy and a change of coordinates hold the package's row before they write where a file is listed, so a
// removal reads the suites of its files after every such write has ended (R-DEB-013, Q-DEB-76730). A remote's fill writes its item first.
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	if repo.Class != formats.Local {
		return nil
	}
	names := map[string]bool{}
	for _, p := range paths {
		if info := f.Classify(formats.Path{Path: p}); info.Package != "" && strings.HasPrefix(p, dirPool+"/") {
			names[info.Package] = true
		}
	}
	for _, n := range slices.Sorted(maps.Keys(names)) {
		if _, _, err := w.EnsureLocked(ctx, repo, n, n); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed items of a Debian repository: the deletion of a package file through the
// format's route, through /files/ or the items API, its move to the trash can (R-DEB-013) and its move to another repository
// (R-STOR-019). The rows of a file in the trash can stay (a build lists files that are not trashed) and go with its permanent removal;
// change_seq of its suites rises either way, so the next generation no longer lists it. A version that has no other file goes with its
// last one. The deletion of a package file is recorded as deb.package.deleted, and so is a move, which takes the file out of every suite of
// the source as a deletion does (Q-DEB-159); the permanent removal of a file already in the trash can writes no second event. The item
// store journals the file (storage.md Q-STOR-792), and the replay after a restore runs this hook again (R-DEB-032).
//
// The ownership of the name was decided before, in the same transaction: by the delete route under the package row lock, and for a
// delete through /files/ or the items API by the generic layer. The writer of this hook is bound to no request and decides none.
//
// In a remote repository the removal of a cached package file takes its version (removeCached), and that of the SHA-256 by-hash file
// an index was parsed from takes the index's rows when no other copy of it is stored (remote_rows.go, storage.md R-STOR-045).
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Remote && len(e.Items) > 0 {
		if err := dropRemovedByHash(ctx, tx, e); err != nil {
			return err
		}
		return f.removeCached(ctx, tx, e)
	}
	if e.Repo.Class != formats.Local || len(e.Items) == 0 {
		return nil
	}
	st, err := storeOf(e.Data)
	if err != nil {
		return err
	}
	byPackage := map[string][]formats.RemovedItem{}
	for _, it := range e.Items {
		info := f.Classify(formats.Path{Path: it.Item.Path})
		if info.Kind != formats.Content || info.Package == "" || !strings.HasPrefix(it.Item.Path, dirPool+"/") {
			continue
		}
		byPackage[info.Package] = append(byPackage[info.Package], it)
	}
	names := make([]string, 0, len(byPackage))
	for n := range byPackage {
		names = append(names, n)
	}
	sort.Strings(names)
	purge := e.Reason != "trash"
	recorded := e.Reason == "delete" || e.Reason == "trash" || e.Reason == "move"
	// The versions this event took along. The files of a version that the same removal takes are gone before the hook runs, so each of
	// them counts no other file of its version: the first takes the version, the others find it gone (a cleanup rule removes every
	// architecture of a version at once).
	took := map[formats.VersionID]bool{}
	for _, name := range names {
		var pkg formats.PackageRef
		bumped := false
		for _, it := range byPackage[name] {
			gone, found, err := st.Removed(ctx, tx, e.Repo.ID, it.Item.ID, it.Item.Path, digestOf(it.SHA256), purge)
			if err != nil {
				return err
			}
			if !found {
				continue
			}
			if !bumped {
				if pkg, _, err = e.Packages.EnsureLocked(ctx, e.Repo, name, name); err != nil {
					return err
				}
				if _, _, err = e.Packages.BumpRevision(ctx, pkg); err != nil {
					return err
				}
				bumped = true
			}
			switch {
			case it.Version != 0 && took[it.Version]:
			case gone.VersionFiles == 0 && it.Version != 0:
				forGood, err := e.ForGood(ctx, it.Version)
				if err != nil {
					return err
				}
				if err := e.Packages.TrashOrDeleteVersion(ctx, it.Version, forGood); err != nil {
					return err
				}
				took[it.Version] = true
			case it.Version != 0:
				// Another architecture's file stays: the version's relations are those of the files left (R-API-086).
				if err := st.RewriteDependencies(ctx, tx, int64(it.Version)); err != nil {
					return err
				}
			}
			if recorded {
				if err := st.RecordPackageDeleted(ctx, tx, rows.PackageDeleted{
					RepoKey: e.Repo.Name.String(), RemovedFile: gone, Actor: e.Actor, Unit: name,
				}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// OnItemsRestored runs in the transaction that brought removed files back from the trash can (R-DEB-013, R-STOR-023): change_seq of
// the suites of each file rises again, so the next generation lists it. The replay after a restore of a backup runs it too, for a file
// the source restored or stored again (R-DEB-032).
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local || len(e.Items) == 0 {
		return nil
	}
	st, err := storeOf(e.Data)
	if err != nil {
		return err
	}
	for _, it := range e.Items {
		info := f.Classify(formats.Path{Path: it.Item.Path})
		if info.Package == "" || !strings.HasPrefix(it.Item.Path, dirPool+"/") {
			continue
		}
		found, err := st.Restored(ctx, tx, e.Repo.ID, it.Item.ID)
		if err != nil {
			return err
		} else if !found {
			continue
		}
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, info.Package, info.Package)
		if err != nil {
			return err
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
		if it.Version != 0 {
			// The restored file's relations count for its version again (R-API-086).
			if err := st.RewriteDependencies(ctx, tx, int64(it.Version)); err != nil {
				return err
			}
		}
	}
	return nil
}

// digestOf is the SHA-256 digest of the stored content as the fixed-size value the rows carry; a digest of another length is the zero
// value.
func digestOf(sum []byte) [32]byte {
	var out [32]byte
	if len(sum) == len(out) {
		copy(out[:], sum)
	}
	return out
}
