package pub

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/archive"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// upload travels from the publish through the item store to OnCommit as the payload of the archive's commit.
type upload struct {
	in            *incoming
	repoKey       string
	shadowing     shadowing
	shadowSkipped bool
}

// OnCommit runs in the transaction that wrote an item (R-PUB-009, R-PUB-010). The archive of a publish takes the package's row lock and its
// fold's row, so that the checks after them run alone among the commits that could break them: the name's spelling and the version once
// (another publish may have taken either meanwhile). It creates the version with the archive as its lead (claiming the package for its
// first version), sets the archive's properties, records the version's row with its pubspec and the texts kept of the archive, the
// version's dependencies from its pubspec (R-PUB-021) and package.published. A remote's fill records the archive it stored (fill.go).
// Anything else is refused: an archive enters a pub repository through its publish or a remote's fill; a file that reached it any other
// way would be one no listing names.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
		return f.commitFill(ctx, tx, c)
	}
	if p, ok := c.Payload.(*upload); ok {
		return f.commitArchive(ctx, tx, c, p)
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"A package archive reaches a pub repository through its publish (dart pub publish, POST api/packages/versions/upload); a write of "+
			"another kind is not accepted.")
}

func (f *Format) commitArchive(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *upload) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	in := p.in
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, in.name(), in.name())
	if err != nil {
		return err
	}
	// The fold's row after the package's: a publish of another spelling waits here for this one and then reads its spelling.
	if held, err := st.LockPackage(ctx, tx, c.Repo.ID, in.fold, in.name()); err != nil {
		return err
	} else if held != in.name() {
		return nameTaken(in.name(), held, c.Repo.Name)
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	if repeat, err := admissible(ctx, st, tx, c.Repo, in, live, time.Now()); err != nil {
		return err
	} else if repeat {
		// The same archive stored meanwhile: the publish finds the repeat when it asks again (publish).
		return versionExists(in.name(), in.version(), c.Repo.Name)
	}
	if len(live) == 0 {
		// A discontinuation the package's last version left behind more than 90 days ago ends with its next first version (R-PUB-013).
		if err := expireDiscontinuation(ctx, st, tx, c.Repo, in.fold, time.Now()); err != nil {
			return err
		}
	}
	claim, id, err := createVersion(ctx, c, p, pkg, live)
	if err != nil {
		return err
	}
	if err := st.PutVersionFacts(ctx, tx, int64(id), in.a.Pubspec.JSON); err != nil {
		return err
	}
	_, at, err := c.Packages.BumpRevision(ctx, pkg)
	if err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, properties(in.a.Pubspec)); err != nil {
		return err
	}
	row := rows.Version{
		RepoID: c.Repo.ID, Fold: in.fold, Name: in.name(), Version: in.version(), Canonical: in.v.Canonical(),
		SortKey: pubver.Key(in.version()), SHA256: in.a.SHA256, Size: c.Size, Pubspec: in.a.Pubspec.JSON, SDK: in.a.Pubspec.SDK,
		Flutter: in.a.Pubspec.Flutter, Readme: text(in.a.Readme), Changelog: text(in.a.Changelog), License: text(in.a.License),
		State: rows.StateLive, PublishedAt: at,
	}
	if err := st.PutVersion(ctx, tx, row); err != nil {
		return err
	}
	pub := rows.Published{
		RepoKey: p.repoKey, Name: in.name(), Version: in.version(), Path: c.Path.Path, SHA256: in.a.SHA256, Size: c.Size, Actor: c.Actor,
	}
	if formats.OwnVersions(live) == 0 {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, p.shadowing.undetermined, p.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}

// createVersion creates the version with the archive as its lead and the search's attributes of its pubspec: a version holds one archive
// (R-PUB-007). The claim runs for it, and for the package's first own version the namespace auto claim (R-REPO-023).
func createVersion(ctx context.Context, c formats.CommitEvent, p *upload, pkg formats.PackageRef, live []formats.VersionRow) (claim string, _ formats.VersionID, err error) {
	in := p.in
	first, ownFirst := len(live) == 0, formats.OwnVersions(live) == 0
	if ownFirst && p.shadowSkipped {
		// The last own version went away between the shadowing check and this commit: R-REPO-048 has not been asked. The client retries.
		return "", 0, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			in.name()+" lost its last version while this publish ran; try again.", errs.WithRetryAfter(time.Second))
	}
	target := formats.Target{Package: in.name(), Version: in.version(), Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return "", 0, err
	}
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, in.name())
		if err != nil {
			return "", 0, err
		}
		claim = res.String()
	}
	id, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: in.version(), DisplayVersion: in.version(), LeadItem: &c.Item, Attributes: versionAttributes(in.a.Pubspec.JSON),
		CreatedBy: c.Actor,
	})
	return claim, id, err
}

// text is a text kept of the archive as the rows keep it.
func text(f *archive.File) *rows.Text {
	if f == nil {
		return nil
	}
	return &rows.Text{Name: f.Name, Text: f.Text, Size: f.Size, Cut: f.Cut}
}
