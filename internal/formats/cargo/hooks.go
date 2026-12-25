package cargo

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
)

// upload travels from the publish through the item store to OnCommit as the payload of the .crate's commit.
type upload struct {
	in            *incoming
	repoKey       string
	shadowing     shadowing
	shadowSkipped bool
}

// OnCommit runs in the transaction that wrote an item (R-CARGO-010, R-CARGO-011). The .crate of a publish takes the crate's package row
// lock, so that the checks after it run alone among the commits that could break them: the name's spelling and the version once (another
// publish may have taken either meanwhile). It creates the version (claiming the crate for its first one) with the rows of its
// dependencies (R-API-086), sets the .crate's properties and records the version's row with its line and package.published. A remote's fill records what it stored (commitFill). Anything else
// is refused: a crate enters a local Cargo repository through its publish; a file that reached it any other way would be one no index
// file lists.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
		return f.commitFill(ctx, tx, c)
	}
	p, ok := c.Payload.(*upload)
	if !ok {
		return errs.E(errs.Conflict, errs.CodeConflict,
			"A crate reaches a Cargo repository through its publish (cargo publish, PUT api/v1/crates/new); a write of another kind is not accepted.")
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	in := p.in
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, in.canonical, in.pub.Name)
	if err != nil {
		return err
	}
	repeat, err := in.admit(ctx, st, tx, c.Repo.ID)
	switch {
	case err != nil:
		return err
	case repeat:
		// The same .crate stored meanwhile: the publish finds the repeat when it asks again (publish).
		return versionExists(in.pub.Name, in.pub.Vers)
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if semver.Canon(v.Version) == in.versionCanon {
			return versionExists(in.pub.Name, v.Version)
		}
	}
	first, ownFirst := len(live) == 0, formats.OwnVersions(live) == 0
	if ownFirst && p.shadowSkipped {
		// The last own version went away between the shadowing check and this commit: R-REPO-048 has not been asked.
		return retryLater(in.pub.Name)
	}
	target := formats.Target{Package: in.canonical, Version: in.pub.Vers, Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	claim := ""
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, in.canonical)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	id, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: in.pub.Vers, DisplayVersion: in.pub.Vers, LeadItem: &c.Item, Attributes: in.facts, CreatedBy: c.Actor,
	})
	if err != nil {
		return err
	}
	if err := st.PutVersionFacts(ctx, tx, int64(id), in.line); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, properties(in.manifest)); err != nil {
		return err
	}
	row := rows.Version{
		RepoID: c.Repo.ID, Canonical: in.canonical, Name: in.pub.Name, VersionCanon: in.versionCanon, Version: in.pub.Vers,
		Cksum: in.cksum, Line: in.line, Facts: in.facts, Readme: in.readme, State: rows.StateLive,
	}
	if err := st.PutVersion(ctx, tx, row); err != nil {
		return err
	}
	pub := rows.Published{
		RepoKey: p.repoKey, Canonical: in.canonical, Name: in.pub.Name, Version: in.pub.Vers, Path: c.Path.Path,
		SHA256: in.cksum, Size: c.Size, Actor: c.Actor,
	}
	if ownFirst {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, p.shadowing.undetermined, p.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}
