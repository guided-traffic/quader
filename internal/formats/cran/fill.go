package cran

import (
	"context"
	"errors"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/pkgfile"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// What a remote checks of a package file it fetched before it stores it (R-CRAN-017): the engine has held the file to its entry's SHA256
// or MD5sum (BeforeArtifact) before the hook runs; the hook reads the file as an upload's is read and holds it to its path.
//
//	file ─▶ pkgfile.Read (R-CRAN-004) ─▶ the file its path names, in its directory (placed), else 502 upstream_package_mismatch
//	     ─▶ OnCommit: the version created or joined, the file's properties, its row from the stored bytes (commitFill), the directory's
//	        revision raised, so the next index and archive.rds of every replica see it

// filled travels from InspectFill to OnCommit: the file's row read from the stored bytes.
type filled struct{ file rows.File }

// InspectsFill implements [formats.FillInspector]: every package file a remote fetches.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	l, ok := parsePath(p.Path)
	return ok && l.kind == kindFile
}

// StreamsFill implements [formats.FillStreamer]: a package file may be large and streams to the client that leads its fetch while it
// arrives; a refusal of the hook aborts that answer.
func (a remoteAdapter) StreamsFill(p formats.Path) bool { return a.InspectsFill(p) }

// InspectFill implements [formats.FillInspector] (R-CRAN-017): the file is read within the format's bounds and must be the file its path
// names, in its directory (placed). A file Quader does not read, or that is another package's, is 502 and is not stored.
func (a remoteAdapter) InspectFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	l, ok := parsePath(p.Path)
	if !ok || l.kind != kindFile {
		return nil, nil
	}
	_, _, archive, ok := splitExt(l.file)
	if !ok {
		return nil, notTheFile(l.file, "its name is no R package file's", nil)
	}
	pkg, err := readSpool(ctx, sp, archive, untrusted.DefaultLimits().Tighten(a.f.Descriptor().Limits))
	if err != nil {
		var pe *pkgfile.Error
		if !errors.As(err, &pe) {
			return nil, err
		}
		return nil, notTheFile(l.file, pe.Reason, err)
	}
	if err := placed(l, pkg); err != nil {
		e, _ := errs.As(err)
		return nil, notTheFile(l.file, strings.TrimSuffix(e.Detail, "."), err)
	}
	r := fileRow(l, pkg, sp)
	return &formats.Inspection{Package: pkg.Name, Version: r.Version, Properties: propertiesOf(l, pkg), Payload: &filled{file: r}}, nil
}

// notTheFile is the 502 of a fetched file that is not the package its path names: nothing is stored.
func notTheFile(file, why string, cause error) error {
	opts := []errs.Option{}
	if cause != nil {
		opts = append(opts, errs.WithCause(cause))
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch,
		"The upstream's "+short(file)+" is not the R package its path names ("+short(why)+"); it is not stored.", opts...)
}

// commitFill records a package file a remote stored (R-CRAN-015, R-CRAN-017), so that the screens, the cleanup, the held names of the index
// and archive.rds see a remote's versions as a local's: the name's package row lock first, the version created or joined, the file's
// properties, its row, and the revision of its directory. A remote claims nothing and publishes nothing: its index is its upstream's. A
// version its directory holds under another file is refused, as an upload's is (Q-CRAN-15).
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	var fp *filled
	if c.Inspection != nil {
		fp, _ = c.Inspection.Payload.(*filled)
	}
	if fp == nil {
		return errs.E(errs.Conflict, errs.CodeConflict, "A CRAN remote stores package files of a contrib directory only.")
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	r := fp.file
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, r.Name, r.Name)
	if err != nil {
		return err
	}
	if _, err := st.RaiseRevision(ctx, tx, c.Repo.ID, r.Dir); err != nil {
		return err
	}
	held, found, err := st.VersionFile(ctx, tx, c.Repo.ID, r.Dir, r.Name, r.Canon)
	switch {
	case err != nil:
		return err
	case found && held.ItemID != c.Item.ID:
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "The remote holds "+r.Name+" "+held.Version+" in "+r.Dir+
			" as "+held.File+", which R holds equal to the upstream's "+short(r.File)+"; it is not stored again.")
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	if err := joinVersion(ctx, c, pkg, live, r.Version); err != nil {
		return err
	}
	props := map[string]string{"cran.dir": r.Dir}
	if r.Built != "" {
		props["cran.built"] = r.Built
	}
	if err := c.Packages.SetProperties(ctx, c.Item, props); err != nil {
		return err
	}
	r.ItemID, r.RepoID, r.Size = c.Item.ID, c.Repo.ID, c.Size
	copy(r.SHA256[:], c.Digests.SHA256)
	if len(c.Digests.MD5) == len(r.MD5) {
		copy(r.MD5[:], c.Digests.MD5)
	}
	if found {
		// The same item filled again: its row stays.
		return nil
	}
	return st.PutFile(ctx, tx, r)
}
