package cran

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
)

// OnCommit runs in the transaction that wrote a package file (R-CRAN-010, R-CRAN-011). It takes the package row lock of the name, the
// row of its folded spelling and the revision of the file's contrib directory (R-CRAN-008), so that the checks after them run alone
// among the commits that could break them: one spelling per name (R-CRAN-003), the version once in its directory (Q-CRAN-15) and the
// name's first version (another upload may have taken it meanwhile). It creates the version, or joins the version R holds equal that
// holds a file of another directory, sets the file's properties, records the file's row and records package.published. Anything else is
// refused: a file enters a CRAN repository through its upload, the deploy through /files/ included, or a remote's fill (commitFill,
// R-CRAN-017); a file that reached it any other way would be one no index lists.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if p, ok := c.Payload.(*upload); ok {
		return f.commitFile(ctx, tx, c, p)
	}
	if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
		return f.commitFill(ctx, tx, c)
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"A package file reaches a CRAN repository through its upload (PUT of src/contrib/<file> or of a binary's directory) or a deploy "+
			"through /files/; a write of another kind is not accepted.")
}

func (f *Format) commitFile(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *upload) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	r := p.file
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, r.Name, r.Name)
	if err != nil {
		return err
	}
	held, err := st.TakeName(ctx, tx, c.Repo.ID, r.Name)
	if err != nil {
		return err
	}
	if held != r.Name {
		return nameTaken(r.Name, held, p.where)
	}
	if _, err := st.RaiseRevision(ctx, tx, c.Repo.ID, r.Dir); err != nil {
		return err
	}
	copy(r.SHA256[:], c.Digests.SHA256)
	repeat, err := admit(ctx, st, tx, c.Repo.ID, r, p.where)
	switch {
	case err != nil:
		return err
	case repeat:
		// The same bytes stored meanwhile: the upload finds the repeat when it asks again (publish).
		return versionExists(r.Name, r.Version, r.Version, p.where)
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first, ownFirst := len(live) == 0, formats.OwnVersions(live) == 0
	if ownFirst && p.shadowSkipped {
		// The last own version went away between the shadowing check and this commit: R-REPO-048 has not been asked.
		return retryLater(r.Name)
	}
	target := formats.Target{Package: r.Name, Version: r.Version, Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	claim := ""
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, r.Name)
		if err != nil {
			return err
		}
		claim = res.String()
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
	if err := st.PutFile(ctx, tx, r); err != nil {
		return err
	}
	pub := rows.Published{RepoKey: p.repoKey, Name: r.Name, Version: r.Version, Path: c.Path.Path, SHA256: r.SHA256, Size: c.Size, Actor: c.Actor}
	if ownFirst {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, p.shadowing.undetermined, p.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}

// joinVersion links the file to its version (R-CRAN-001, R-CRAN-003): a version holds its source package and its binaries, and a
// version R holds equal to a stored one is that version (`1.0-2` joins `1.0.2`); the first file creates the version, as its upload
// writes it, and leads it.
func joinVersion(ctx context.Context, c formats.CommitEvent, pkg formats.PackageRef, live []formats.VersionRow, v string) error {
	_, err := linkVersion(ctx, c.Packages, pkg, live, formats.NewVersion{Version: v, DisplayVersion: v, LeadItem: &c.Item, CreatedBy: c.Actor})
	return err
}

// linkVersion links nv's lead item to the live version R holds equal to nv's, or creates nv with it as its lead, and returns the version.
func linkVersion(ctx context.Context, pw formats.PackageWriter, pkg formats.PackageRef, live []formats.VersionRow, nv formats.NewVersion) (formats.VersionID, error) {
	want, err := version.Parse(nv.Version)
	if err != nil {
		return 0, err
	}
	for _, row := range live {
		if have, err := version.Parse(row.Version); err == nil && version.Compare(have, want) == 0 {
			return row.ID, pw.LinkItem(ctx, *nv.LeadItem, row.ID, false)
		}
	}
	return pw.InsertVersion(ctx, pkg, nv)
}
