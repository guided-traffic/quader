package vsx

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// OnCommit runs in the transaction that wrote an item (R-VSX-013). A remote's fill of a .vsix records the version with the .vsix of its
// platform, the file's property and row with its signature's check, so that the screens, the search and the cleanup rules see a remote's
// versions; nothing is claimed and no event is recorded, as no one in Quader published anything. A local's publish records the same rows
// and the package.published event, after the checks that need the name's lock (commitPublish). Anything else is refused: a .vsix enters
// through a remote's fill or a publish, never by a path (R-VSX-029).
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
		return commitFill(ctx, tx, c)
	}
	if up, ok := c.Payload.(*upload); ok && c.Repo.Class == formats.Local {
		return commitPublish(ctx, tx, c, up)
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"A VS Code extension reaches a repository through its upstream or through a publish (POST "+pathPublish+"); a write of another kind is not accepted.")
}

// commitPublish records a published .vsix (R-VSX-028). It takes the package row's lock, so that the checks after it run alone among the
// commits that could break them: the once-rule and the name's first version. It writes the version, the .vsix of its platform, the
// format's rows and package.published.
func commitPublish(ctx context.Context, tx formats.Tx, c formats.CommitEvent, up *upload) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	id := up.loc.ext.id()
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, id, up.contents.Namespace+"."+up.contents.Name)
	if err != nil {
		return err
	}
	var sum [32]byte
	copy(sum[:], c.Digests.SHA256)
	if repeat, err := admit(ctx, st, tx, c.Repo.ID, up.loc, sum); err != nil {
		return err
	} else if repeat {
		return versionExists(up.loc) // stored meanwhile: the publish finds the repeat when it asks again
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first, ownFirst := len(live) == 0, formats.OwnVersions(live) == 0
	if ownFirst && up.shadowSkipped {
		return retryLater(id)
	}
	if err := c.Packages.Claim(ctx, deployTarget(up.loc), formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	pub := rows.Published{RepoKey: up.repoKey, Name: id, Version: up.loc.version, Path: c.Path.Path, SHA256: sum, Size: c.Size, Actor: c.Actor}
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, id)
		if err != nil {
			return err
		}
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = res.String(), up.shadowing.undetermined, up.shadowing.shadowed
	}
	if err := joinVersion(ctx, c, pkg, live, up.loc.version, up.contents.PreRelease); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, c.Inspection.Properties); err != nil {
		return err
	}
	if err := st.PutPublished(ctx, tx, c.Repo.ID, id, up.versionRow(time.Now().UTC()), up.fileRow(c.Item.ID)); err != nil {
		return err
	}
	if err := st.RecordPublished(ctx, tx, pub); err != nil {
		return err
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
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
	if err := joinVersion(ctx, c, pkg, live, l.version, fa.info.Manifest.PreRelease); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, c.Inspection.Properties); err != nil {
		return err
	}
	f := rows.File{ItemID: c.Item.ID, Version: l.version, Platform: string(l.platform), Signature: fa.signature, KeyID: fa.keyID}
	f.Contents, f.Assets = contentsOf(fa.info)
	if err := st.PutFile(ctx, tx, c.Repo.ID, l.ext.id(), f); err != nil {
		return err
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
}

// joinVersion links the .vsix to the live version of its string, as its lead where the version has none, or creates the version with it
// as its lead: a version holds one .vsix per target platform (R-VSX-001). The .vsix that creates the version says whether it is a
// pre-release by its flag (pre, Q-VSX-114); a later platform's .vsix joins the version as it is (Q-VSX-115).
func joinVersion(ctx context.Context, c formats.CommitEvent, pkg formats.PackageRef, live []formats.VersionRow, v string, pre bool) error {
	for _, row := range live {
		if row.Version == v {
			return c.Packages.LinkItem(ctx, c.Item, row.ID, row.LeadItem == 0)
		}
	}
	_, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: v, DisplayVersion: v, LeadItem: &c.Item, CreatedBy: c.Actor, Prerelease: pre})
	return err
}
