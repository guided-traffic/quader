package rubygems

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// upload travels from the push through the item store to OnCommit as the payload of the .gem's commit.
type upload struct {
	in            *incoming
	repoKey       string
	shadowing     shadowing
	shadowSkipped bool
}

// kept is the payload of the attestations a push keeps beside its .gem (R-GEMS-009, Q-GEMS-37): a companion of the .gem's commit that no
// version links, so that a read of it is no fetch of the version (FetchAnyFile).
type kept struct{}

// OnCommit runs in the transaction that wrote an item (R-GEMS-009, R-GEMS-010). The .gem of a push takes the gem's package row lock and
// its fold's row, so that the checks after them run alone among the commits that could break them: the name's spelling, the file once
// and the version's spelling (another push may have taken either meanwhile). It joins the version of its string or creates it (claiming
// the gem for its first version), sets the .gem's properties, records the file's row with its specification and its info line, writes
// what the version declares (its dependencies and its Ruby) and the gem's info MD5 anew and records package.published. The attestations kept beside the .gem change no row. Anything else is refused: a
// gem enters a RubyGems repository through its push or a deploy to its path; a file that reached it any other way would be one no index
// lists. A remote's fill is commitFill's (hooks_remote.go).
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if c.Origin == formats.OriginFill {
		return f.commitFill(ctx, tx, c)
	}
	switch p := c.Payload.(type) {
	case *upload:
		return f.commitGem(ctx, tx, c, p)
	case *kept:
		return nil
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"A gem reaches a RubyGems repository through its push (gem push, POST api/v1/gems) or a deploy to gems/<full>.gem; a write of "+
			"another kind is not accepted.")
}

func (f *Format) commitGem(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *upload) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	in := p.in
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, in.name(), in.name())
	if err != nil {
		return err
	}
	// The fold's row after the package's: a push of another spelling waits here for this one and then reads its spelling.
	if held, err := st.LockGem(ctx, tx, c.Repo.ID, in.fold, in.name()); err != nil {
		return err
	} else if held != in.name() {
		return nameTaken(in.name(), held)
	}
	repeat, files, err := admissible(ctx, st, tx, c.Repo.ID, in.key(), time.Now())
	switch {
	case err != nil:
		return err
	case repeat != nil:
		// The same .gem stored meanwhile: the push finds the repeat when it asks again (publish).
		return versionExists(in.name(), in.label())
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	vid, claim, ownFirst, err := joinVersion(ctx, c, p, pkg, live)
	if err != nil {
		return err
	}
	_, at, err := c.Packages.BumpRevision(ctx, pkg)
	if err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, properties(in.spec)); err != nil {
		return err
	}
	row := rows.File{
		RepoID: c.Repo.ID, Fold: in.fold, Name: in.name(), Version: in.version(), Platform: in.full.Platform,
		SHA256: in.gem.SHA256, Size: c.Size,
		Prerelease: in.spec.Version.Prerelease(), Spec: in.specJSON, Attestations: in.attestations != nil, State: rows.StateLive,
		PublishedAt: at,
	}
	// A file of a yanked version is yanked with it: a version is yanked as a whole (R-GEMS-012).
	row.Yanked, row.YankReason = versionYank(files, in.version())
	// The line's created_at is the file's publish time in Quader (R-GEMS-005), read from PostgreSQL after the lock.
	row.Line = specLine(in.spec, in.full.Platform, in.gem.Checksum(), at)
	if err := st.PutFile(ctx, tx, row); err != nil {
		return err
	}
	// What the version declares is what its live files declare together (R-GEMS-025).
	if err := st.PutVersionFacts(ctx, tx, int64(vid), c.Repo.ID, in.fold, in.version()); err != nil {
		return err
	}
	if err := refreshInfo(ctx, st, tx, c.Repo.ID, in.fold); err != nil {
		return err
	}
	pub := rows.Published{
		RepoKey: p.repoKey, Name: in.name(), Version: in.version(), Platform: in.full.Platform, Path: c.Path.Path,
		SHA256: in.gem.SHA256, Size: c.Size, Actor: c.Actor,
	}
	if ownFirst {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, p.shadowing.undetermined, p.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}

// specLine is the line of the gem's info file Quader writes for a file whose name ends in part (R-GEMS-005): the version and that part,
// its runtime dependencies, its checksum, its requirements on Ruby and RubyGems, the specification's platform as the key platform where
// part is a content address, and its publish time.
func specLine(s gemfile.Spec, part, checksum string, at time.Time) string {
	l := index.FromSpec(s, checksum, at)
	l.Platform = indexPlatform(part)
	if names.Address(part) {
		l.BuiltFor = s.Platform
	}
	return l.String()
}

// joinVersion links the .gem to the live version of its string, or creates the version with the .gem as its lead: a version holds one
// file per name (R-GEMS-003). Either is a write of the gem its owners may do (R-AUTHZ-018); for the gem's first own version, a file that
// joins a copy of an upstream's version included, the namespace auto claim runs (R-REPO-023). It returns the version.
func joinVersion(ctx context.Context, c formats.CommitEvent, p *upload, pkg formats.PackageRef, live []formats.VersionRow) (vid formats.VersionID, claim string, ownFirst bool, err error) {
	in := p.in
	first := len(live) == 0
	ownFirst = formats.OwnVersions(live) == 0
	if ownFirst && p.shadowSkipped {
		// The last own version went away between the shadowing check and this commit: R-REPO-048 has not been asked. The client retries.
		return 0, "", false, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			in.name()+" lost its last version while this push ran; try again.", errs.WithRetryAfter(time.Second))
	}
	target := formats.Target{Package: in.name(), Version: in.version(), Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return 0, "", false, err
	}
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, in.name())
		if err != nil {
			return 0, "", false, err
		}
		claim = res.String()
	}
	for _, v := range live {
		if v.Version == in.version() {
			return v.ID, claim, ownFirst, c.Packages.LinkItem(ctx, c.Item, v.ID, v.LeadItem == 0)
		}
	}
	vid, err = c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: in.version(), DisplayVersion: in.version(), LeadItem: &c.Item, CreatedBy: c.Actor,
	})
	return vid, claim, ownFirst, err
}
