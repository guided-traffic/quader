package vsx

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// OnCommit runs in the transaction that wrote an item (R-VSX-013). A remote's fill of a .vsix records the version with the .vsix of its
// platform, the file's property and row with its signature's check, so that the screens, the search and the cleanup rules see a remote's
// versions; nothing is claimed and no event is recorded, as no one in Quader published anything. Anything else is refused: until the
// class local (VSX-11) a .vsix enters a repository of the format through a remote's fill alone.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
		return commitFill(ctx, tx, c)
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"A VS Code extension reaches this repository through its upstream; a write of another kind is not accepted.")
}

// commitFill records a .vsix a remote stored: the version of its extension, created with it as its lead or joined by it as the file of
// another platform, and its row. A fill InspectFill did not read records nothing.
func commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	l, ok := fetchedVSIX(c.Path)
	if !ok || c.Inspection == nil {
		return nil
	}
	fa, ok := c.Inspection.Payload.(*filled)
	if !ok {
		return nil
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	display := l.ext.id()
	if id, err := names.ParseID(fa.info.Manifest.Publisher + "." + fa.info.Manifest.Name); err == nil && id.Fold() == l.ext.id() {
		display = id.String()
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, l.ext.id(), display)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	if err := joinVersion(ctx, c, pkg, live, l.version); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, c.Inspection.Properties); err != nil {
		return err
	}
	f := rows.File{ItemID: c.Item.ID, Version: l.version, Platform: string(l.platform), Signature: fa.signature, KeyID: fa.keyID}
	if err := st.PutFile(ctx, tx, c.Repo.ID, l.ext.id(), f); err != nil {
		return err
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
}

// joinVersion links the .vsix to the live version of its string, as its lead where the version has none, or creates the version with it
// as its lead: a version holds one .vsix per target platform (R-VSX-001).
func joinVersion(ctx context.Context, c formats.CommitEvent, pkg formats.PackageRef, live []formats.VersionRow, v string) error {
	for _, row := range live {
		if row.Version == v {
			return c.Packages.LinkItem(ctx, c.Item, row.ID, row.LeadItem == 0)
		}
	}
	_, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: v, DisplayVersion: v, LeadItem: &c.Item, CreatedBy: c.Actor})
	return err
}
