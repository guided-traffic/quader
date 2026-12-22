package vsx

import (
	"bytes"
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

var _ formats.ItemsCopier = (*Format)(nil)

// OnItemsCopied implements formats.ItemsCopier (R-VSX-029, storage.md R-STOR-019): a version copied into a local repository, from another
// local or from a remote's stored files, is stored there as publishes of its .vsix files store it, in the copy's transaction. The paths
// are the same in both layouts, so the platform has linked each file to the source's blob; the copier reads no byte of it and decides
// what a publish decides under the name's lock: the once-rule for each platform, the ownership and, for the name's first version, the auto
// claim, as the caller of the copy. The rows come from what the source's row keeps of the .vsix (Q-VSX-85); a remote's registry signature
// stays with the remote, so the copy has No signature (Q-VSX-29). A move's removal is the source's removal hook's (delete.go).
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return errs.E(errs.Conflict, errs.CodeConflict, "A VS Code extension repository takes a copy of a version of an extension, with its .vsix files; this unit is none.")
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	files, err := copiedFiles(ctx, tx, st, e)
	if err != nil {
		return err
	}
	id := files[0].loc.ext.id()
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, id, files[0].contents.Namespace+"."+files[0].contents.Name)
	if err != nil {
		return err
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first := len(live) == 0
	if err := e.Packages.Claim(ctx, deployTarget(files[0].loc), formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	w := copyWrite{st: st, e: e, pkg: pkg}
	for _, v := range live {
		if v.Version == files[0].loc.version {
			w.vid = v.ID
		}
	}
	if first {
		res, err := e.Packages.AutoClaim(ctx, id)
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

// copiedFile is a .vsix of a copied version with what the source's row keeps of it.
type copiedFile struct {
	published
	it  formats.CopiedItem
	sum [32]byte
}

// copiedFiles reads the source's row of every .vsix of the unit, the source version's lead first: each must be live, at the path of its
// row, with the row's bytes.
func copiedFiles(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent) ([]copiedFile, error) {
	var out []copiedFile
	for _, it := range e.Items {
		l, ok := parseStored(it.Target.Path)
		src, found, err := st.FileByItem(ctx, tx, e.Source.ID, it.Source.ID)
		if err != nil {
			return nil, err
		}
		if !ok || l.kind != fileVSIX || !found || src.Folded != l.ext.id() || src.Version != l.version || src.Platform != string(l.platform) ||
			src.Contents.Name == "" || !bytes.Equal(it.SHA256, src.SHA256[:]) {
			return nil, errs.E(errs.Conflict, errs.CodeConflict,
				short(it.Source.Path)+" is not described as a .vsix in the source; "+e.Package+" "+e.Version+" is not copied.")
		}
		out = append(out, copiedFile{published: published{loc: l, contents: src.Contents, assets: src.Assets}, it: it, sum: src.SHA256})
	}
	if len(out) == 0 {
		return nil, errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" has no .vsix in the source; it is not copied.")
	}
	lead := func(c copiedFile) int {
		if c.it.Source.ID == e.SourceVersion.LeadItem {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(out, func(a, b copiedFile) int { return cmp.Compare(lead(a), lead(b)) })
	return out, nil
}

// copyWrite stores the files of one copied version in the target.
type copyWrite struct {
	st  Store
	e   formats.CopyEvent
	pkg formats.PackageRef
	// vid is the target's version, 0 until a file of the unit created it.
	vid formats.VersionID
	// claim is the auto claim's outcome of the name's first version, recorded with the first file the copy stores.
	claim   string
	changed bool
}

// store stores one .vsix in the target as commitPublish stores a published one; the same copy again changes nothing.
func (w *copyWrite) store(ctx context.Context, tx formats.Tx, c copiedFile) error {
	e := w.e
	if repeat, err := admit(ctx, w.st, tx, e.Target.ID, c.loc, c.sum); err != nil || repeat {
		return err
	}
	var err error
	if w.vid != 0 {
		err = e.Packages.LinkItem(ctx, c.it.Target, w.vid, false)
	} else {
		w.vid, err = e.Packages.InsertVersion(ctx, w.pkg, formats.NewVersion{
			Version: c.loc.version, DisplayVersion: c.loc.version, LeadItem: &c.it.Target, Attributes: e.SourceVersion.Attributes, CreatedBy: e.Actor,
			Prerelease: c.contents.PreRelease,
		})
	}
	if err != nil {
		return err
	}
	if err := e.Packages.SetProperties(ctx, c.it.Target, map[string]string{propPlatform: string(c.loc.platform)}); err != nil {
		return err
	}
	if err := w.st.PutPublished(ctx, tx, e.Target.ID, c.loc.ext.id(), c.versionRow(time.Now().UTC()), c.fileRow(c.it.Target.ID)); err != nil {
		return err
	}
	w.changed = true
	pub := rows.Published{
		RepoKey: e.Target.Name.String(), Name: c.loc.ext.id(), Version: c.loc.version, Path: c.it.Target.Path, SHA256: c.sum, Size: c.it.Size,
		Actor: e.Actor, Claim: w.claim, CopiedFrom: e.Source.Name.String(),
	}
	w.claim = ""
	return w.st.RecordPublished(ctx, tx, pub)
}
