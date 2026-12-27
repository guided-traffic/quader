package composer

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
)

// upload travels from the upload through the item store to OnCommit as the payload of the archive's commit.
type upload struct {
	in            *archived
	repoKey       string
	shadowing     shadowing
	shadowSkipped bool
}

// OnCommit runs in the transaction that wrote an item (R-COMPOSER-009, R-COMPOSER-011). The archive of an upload takes the package's row
// lock, so that the checks after it run alone among the commits that could break them: the version once and the bound of a package's
// versions (another upload may have taken either meanwhile). It creates the version (claiming the package for its first one), sets the
// archive's properties and records the version's row with its entry and its README, the PHP and the packages it requires (R-COMPOSER-026) and
// package.published. A remote's archive is commitFill's
// (hooks_remote.go). Anything else is refused: a version enters a local Composer repository through its upload; a file that reached it any
// other way would be one no document lists.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
		return f.commitFill(ctx, tx, c)
	}
	p, ok := c.Payload.(*upload)
	if !ok {
		return errs.E(errs.Conflict, errs.CodeConflict,
			"A version reaches a Composer repository through its upload (PUT <name>/<version>.zip, also through /files/); a write of "+
				"another kind is not accepted.")
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	in := p.in
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, in.name, in.name)
	if err != nil {
		return err
	}
	repeat, _, err := in.admit(ctx, st, tx, c.Repo.ID)
	switch {
	case err != nil:
		return err
	case repeat:
		// The same archive stored meanwhile: the upload finds the repeat when it asks again (upload).
		return versionExists(in.name, in.version)
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if n, err := semver.Normalize(v.Version); err == nil && n == in.normalized {
			return versionExists(in.name, v.Version)
		}
	}
	if len(live) >= MaxVersions {
		return tooManyVersions(in.name)
	}
	first, ownFirst := len(live) == 0, formats.OwnVersions(live) == 0
	if ownFirst && p.shadowSkipped {
		// The last own version went away between the shadowing check and this commit: R-REPO-048 has not been asked.
		return retryLater(in.name)
	}
	target := formats.Target{Package: in.name, Version: in.version, Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	claim := ""
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, in.name)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	id, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: in.version, DisplayVersion: in.version, LeadItem: &c.Item, Attributes: versionAttributes(in.entry), CreatedBy: c.Actor,
	})
	if err != nil {
		return err
	}
	if err := st.PutVersionFacts(ctx, tx, int64(id), in.entry); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, properties(in.name, in)); err != nil {
		return err
	}
	row := rows.Version{
		RepoID: c.Repo.ID, Name: in.name, Normalized: in.normalized, Version: in.version, SortKey: semver.Key(in.version),
		SHA1: in.sha1, SHA256: in.sha256, Entry: in.entry, Readme: in.readme, State: rows.StateLive,
	}
	if err := st.PutVersion(ctx, tx, row); err != nil {
		return err
	}
	pub := rows.Published{
		RepoKey: p.repoKey, Name: in.name, Version: in.version, Path: c.Path.Path, SHA256: in.sha256, Size: c.Size, Actor: c.Actor,
	}
	if ownFirst {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, p.shadowing.undetermined, p.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}
