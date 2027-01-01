package deb

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// The copy of a Debian version to another repository (storage.md R-STOR-019, debian.md Q-DEB-158): VersionClosure names the package
// files of the version and the path each takes in the target, OnItemsCopied stores them there as uploads of the same bytes with the
// source's coordinates. No byte is read; the target builds and signs its own indexes.

var (
	_ formats.VersionCopier = (*Format)(nil)
	_ formats.ItemsCopier   = (*Format)(nil)
)

// VersionClosure implements formats.VersionCopier (R-STOR-019, Q-DEB-158): a version is its package files, one per architecture, each
// at the canonical pool path of Q-DEB-5 in the target. A local repository stores its files there already. A remote stores them at its
// upstream's path, which names the upstream's component and is no path of the target's layout, so its file lands where an upload of the
// same bytes would. A remote's file the describe job has not read yet has no source package and so no path: it is refused, and the
// version with it, until the job has run (R-DEB-037); the refusal queues that job again (undescribed). A version is copied under its own
// name and version, both of its control data. Two files a remote cached of one architecture have one path in the target: the same bytes are
// copied once, other bytes refused as an upload's.
func (f *Format) VersionClosure(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, v formats.CopyVersion) ([]formats.ClosureItem, error) {
	if v.TargetPackage != v.Package || v.TargetVersion != v.Version {
		return nil, errs.E(errs.Unprocessable, errs.CodeRenameNotSupported,
			"A Debian package is copied under its own name and version: both are written in its control data.")
	}
	st, err := storeOf(ports.FormatData(ID))
	if err != nil {
		return nil, err
	}
	files, err := st.CopyFiles(ctx, repo.ID, v.Package, v.Version)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no version "+v.Version+" of "+v.Package+".")
	}
	out := make([]formats.ClosureItem, 0, len(files))
	taken := map[string]rows.CopyFile{}
	for _, c := range files {
		item := formats.ClosureItem{Source: c.Path, Target: c.Path}
		switch {
		case !c.Described:
			if item.Refusal, err = undescribed(ctx, st, repo, v.Package, c.Path); err != nil {
				return nil, err
			}
		case repo.Class != formats.Local:
			item.Target = PoolPath(c.Source, c.Package, c.Version, c.Architecture)
			first, found := taken[item.Target]
			if found && first.SHA256 == c.SHA256 {
				continue
			}
			if found {
				item.Refusal = errs.E(errs.Conflict, errs.CodeDebVersionExists, "The source holds "+first.Path+" and "+c.Path+" with different bytes "+
					"for one package, version and architecture, and the target stores one. Delete one of them in the source and copy the version again.")
			} else {
				taken[item.Target] = c
			}
		}
		out = append(out, item)
	}
	return out, nil
}

// undescribed refuses a package file of pkg the source holds no row of. A remote's cached file gets its row from the job deb-remote-describe
// (R-DEB-037); the refusal queues that job again in a transaction of its own, so that "in a moment" holds also after a job that ended
// after its attempts (npm.md Q-NPM-132), with npm's code of a copy that passes in a moment (npm.md Q-NPM-133). A local file gets its row
// with its upload: one without it is not copied. err is the queue's.
func undescribed(ctx context.Context, st Store, repo formats.RepoRef, pkg, path string) (refusal, err error) {
	if repo.Class != formats.Remote {
		return errs.E(errs.Conflict, errs.CodeConflict, path+" is not described in the source; it is not copied."), nil
	}
	if err := st.QueueDescribeAgain(ctx, repo.ID, pkg); err != nil {
		return nil, err
	}
	return errs.E(errs.Conflict, errs.CodeNotDescribedYet, path+" is not described in the source yet: the remote reads its control data "+
		"from the cached file in the background. Copy the version again in a moment."), nil
}

// copiedFile is a package file of a copied unit with the source's row and coordinates.
type copiedFile struct {
	it  formats.CopiedItem
	src rows.Binary
}

// OnItemsCopied implements formats.ItemsCopier (R-STOR-019, Q-DEB-158): the package files of a version copied into a local Debian
// repository are stored there as an upload of the same bytes stores them, in the copy's transaction. Each keeps its architecture and
// takes the source's coordinates (a cached file those its upstream's indexes list it in, R-DEB-025): a distribution or a component the
// target does not have yet is created, as an upload that names it creates it, within the bounds of R-DEB-009. The raise of the suites
// queues the target's index build, which lists the files and signs the release with the target's own key (Q-DEB-157). It decides what an
// upload decides:
//
//   - the package ownership of R-AUTHZ-018 and, for the name's first version, the auto claim of R-REPO-023, as the caller of the copy
//     (Q-STOR-762);
//   - a file the target holds with the same bytes gains the source's coordinates, recorded as deb.coordinates.changed, and changes
//     nothing else (Q-DEB-4); other bytes for the same package, version and architecture are refused (deb_version_exists), also when
//     the request held overwrite and also when the target's file is in the trash can; a path another version's file holds is refused
//     (deb_filename_conflict);
//   - a file the source lists in no distribution is refused (deb_distribution_required): the target lists every file it stores.
//
// A copy leaves the source as it is. A move's removal is the source's removal hook's, which records it as a deletion (Q-DEB-159).
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	st, err := storeOf(e.Data)
	if err != nil {
		return err
	}
	files, err := copiedFiles(ctx, tx, st, e)
	if err != nil {
		return err
	}
	lead := files[0]
	name, version := lead.src.Package, lead.src.Version
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, name, name)
	if err != nil {
		return err
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first := len(live) == 0
	var vid formats.VersionID
	for _, v := range live {
		if v.Version == version {
			vid = v.ID
		}
	}
	if err := e.Packages.Claim(ctx, formats.Target{Package: name, Version: version, Path: lead.it.Target.Path, Actions: []formats.Action{formats.ActionDeploy}},
		formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	w := copyWrite{st: st, e: e, pkg: pkg, version: version, vid: vid}
	if first {
		res, err := e.Packages.AutoClaim(ctx, name)
		if err != nil {
			return err
		}
		w.claim = res.String()
	}
	for _, c := range files {
		if err := w.store(ctx, tx, c); err != nil {
			return err
		}
	}
	if !w.changed {
		return nil
	}
	_, _, err = e.Packages.BumpRevision(ctx, pkg)
	return err
}

// copiedFiles reads the source's row of every package file of the unit, the copy of the source version's lead first.
func copiedFiles(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent) ([]copiedFile, error) {
	var out []copiedFile
	for _, it := range e.Items {
		if it.Version != e.SourceVersion.ID {
			continue
		}
		b, found, err := st.CopySource(ctx, tx, e.Source.ID, it.Source.ID)
		if err != nil {
			return nil, err
		}
		if !found {
			refusal, err := undescribed(ctx, st, e.Source, e.Package, it.Source.Path)
			if err != nil {
				return nil, err
			}
			return nil, refusal
		}
		if len(b.Coordinates) == 0 {
			return nil, errs.E(errs.Invalid, errs.CodeDebDistributionRequired,
				"The source lists "+it.Source.Path+" in no distribution, and the target lists every file it stores in one. A remote lists a file "+
					"in the distributions its upstream's indexes name it in; copy it once they are read.")
		}
		c := copiedFile{it: it, src: b}
		if it.Source.ID == e.SourceVersion.LeadItem {
			out = append([]copiedFile{c}, out...)
			continue
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		return nil, errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" has no package file in the source; it is not copied.")
	}
	return out, nil
}

// copyWrite stores the files of one copied unit in the target.
type copyWrite struct {
	st  Store
	e   formats.CopyEvent
	pkg formats.PackageRef
	// version is the version as the package files' control data writes it, the target's version row's.
	version string
	// vid is the target's version, 0 until the first file stored creates it.
	vid formats.VersionID
	// claim is the auto claim's outcome of the name's first version, recorded with the first file the copy creates.
	claim   string
	changed bool
}

// store stores one package file in the target as commitFile and addCoordinates store an upload.
func (w *copyWrite) store(ctx context.Context, tx formats.Tx, c copiedFile) error {
	e, b := w.e, c.src
	sum := digestOf(c.it.SHA256)
	existing, found, err := w.st.BinaryOf(ctx, tx, e.Target.ID, b.Package, b.Version, b.Architecture)
	if err != nil {
		return err
	}
	if err := refuseCopied(c, sum, existing, found); err != nil {
		return err
	}
	if !found {
		if err := w.link(ctx, c.it.Target); err != nil {
			return err
		}
	}
	file := rows.Binary{
		ItemID: c.it.Target.ID, RepoID: e.Target.ID, Path: c.it.Target.Path, SHA256: sum, Size: c.it.Size, Package: b.Package,
		Version: b.Version, Architecture: b.Architecture, Source: b.Source, Control: b.Control, Coordinates: b.Coordinates,
	}
	// Asked here, so that a full index refuses this unit of a copy and not the whole of it at the commit.
	added := file
	added.Coordinates = slices.DeleteFunc(slices.Clone(b.Coordinates), func(at rows.Coordinate) bool { return slices.Contains(existing.Coordinates, at) })
	if err := w.st.IndexTakes(ctx, tx, added); err != nil {
		return err
	}
	res, err := w.st.RecordUpload(ctx, tx, rows.UploadInput{Binary: file, Actor: e.Actor})
	if err != nil {
		return err
	}
	if !res.Created && len(res.Added) == 0 {
		return nil
	}
	w.changed = true
	if res.Created {
		pub := rows.Published{
			RepoKey: e.Target.Name.String(), Path: c.it.Target.Path, Package: b.Package, Version: b.Version, SHA256: sum, Size: c.it.Size,
			Actor: e.Actor, Claim: w.claim, Unit: b.Package + "@" + b.Version, CopiedFrom: e.Source.Name.String(),
		}
		w.claim = ""
		if err := w.st.RecordPublished(ctx, tx, pub); err != nil {
			return err
		}
	} else if err := w.st.RecordCoordinatesChanged(ctx, tx, rows.CoordinatesChangedEvent{
		RepoID: e.Target.ID, RepoKey: e.Target.Name.String(), Path: c.it.Target.Path, SHA256: sum, Added: res.Added, Coordinates: res.Coordinates,
		Actor: e.Actor,
	}); err != nil {
		return err
	}
	return e.Packages.SetProperties(ctx, c.it.Target, rows.FileProperties(b, res.Coordinates))
}

// link links a file the target did not hold to its version, which the first such file creates with itself as the lead.
func (w *copyWrite) link(ctx context.Context, item formats.ItemRef) error {
	if w.vid != 0 {
		return w.e.Packages.LinkItem(ctx, item, w.vid, false)
	}
	v := w.e.SourceVersion
	vid, err := w.e.Packages.InsertVersion(ctx, w.pkg, formats.NewVersion{
		Version: w.version, DisplayVersion: v.DisplayVersion, LeadItem: &item, Attributes: v.Attributes, CreatedBy: w.e.Actor,
	})
	w.vid = vid
	return err
}

// refuseCopied is what an upload of the file's bytes would be refused for in the target.
func refuseCopied(c copiedFile, sum [32]byte, existing rows.Binary, found bool) error {
	b := c.src
	id := b.Package + " " + b.Version + " " + b.Architecture
	switch {
	case found && existing.Trashed:
		return errs.E(errs.Conflict, errs.CodeDebVersionExists,
			id+" is in the target's trash can; restore it there, or copy a new version.")
	case found && (existing.SHA256 != sum || existing.ItemID != c.it.Target.ID):
		return errs.E(errs.Conflict, errs.CodeDebVersionExists,
			id+" is stored in the target already as another file; a package file is never replaced, not even by an overwrite.")
	case !found && len(c.it.Replaced) > 0:
		return errs.E(errs.Conflict, errs.CodeDebFilenameConflict,
			"Another version of "+b.Package+" holds "+c.it.Target.Path+" in the target (versions that differ only by their epoch); copy a new version.")
	}
	return nil
}
