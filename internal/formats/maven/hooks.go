package maven

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
)

// OnCommit runs in the transaction that wrote a file of the layout (R-MVN-006). It takes the package's row lock, so that the checks after
// it run alone among the commits of the package: the build of a base-version file chosen again (R-MVN-028, checkStamp), and the file's
// bytes once (Q-MVN-6, another deploy may have stored the path meanwhile). It writes the version with its first file (claiming the
// package for its first version), makes a POM the version's lead with its facts when it is the newest build's (R-MVN-007, R-MVN-008) and
// writes the rows of the runtime and the dependencies its facts declare (R-MVN-023), raises the package's revision, sets the file's
// properties (R-MVN-003) and records the file's row, its build's (marked stamped when a base-version deploy opened it) and
// package.published. A remote's fill is recorded by commitFill (R-MVN-014). Anything else is refused: a file enters a Maven repository
// through its deploy, the one through /files/ included, or a remote's fill, and a file that reached it any other way would be one no row
// names.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
		return f.commitFill(ctx, tx, c)
	}
	up, ok := c.Payload.(*upload)
	if !ok {
		return errs.E(errs.Conflict, errs.CodeConflict,
			"A file reaches a Maven repository through its deploy (PUT of the file) or a deploy through /files/; a copy, a move or a "+
				"write of a derived file is not accepted.")
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	file, p := up.file.File, up.file.String()
	if c.Replaced {
		// The holder of overwrite replaced the bytes at the path: a Maven file never changes, for every caller (Q-MVN-6).
		return fileExists(p, false)
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, file.Package(), file.Package())
	if err != nil {
		return err
	}
	if up.stamped {
		// Under the lock the build of a base-version file is chosen again: a deploy meanwhile may have changed it (R-MVN-028).
		if err := checkStamp(ctx, tx, st, c.Repo.ID, up); err != nil {
			return err
		}
	}
	sum := sum32(c.Digests.SHA256)
	if row, found, err := st.File(ctx, tx, c.Repo.ID, p); err != nil {
		return err
	} else if found && row.SHA256 != sum {
		return fileExists(p, true)
	}
	claim, ownFirst, err := f.joinVersion(ctx, tx, st, c, pkg, up)
	if err != nil {
		return err
	}
	if _, _, err := c.Packages.BumpRevision(ctx, pkg); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, properties(file)); err != nil {
		return err
	}
	ext := file.Extension
	if up.file.Signature {
		ext += ".asc"
	}
	row := rows.File{
		RepoID: c.Repo.ID, Path: p, GroupID: file.GroupID, ArtifactID: file.ArtifactID, Version: file.Version,
		BuildNumber: file.Build.Number, BuildTime: file.Build.Time, Classifier: file.Classifier, Extension: ext, SHA256: sum,
		Archetype: up.jar.isArchetype(),
	}
	if err := st.PutFile(ctx, tx, row); err != nil {
		return err
	}
	if !file.Build.IsZero() {
		b := rows.Build{
			RepoID: c.Repo.ID, GroupID: file.GroupID, ArtifactID: file.ArtifactID, Version: file.Version,
			Number: file.Build.Number, Time: file.Build.Time, Uploader: c.Actor, Stamped: up.stamped,
		}
		if err := st.PutBuild(ctx, tx, b); err != nil {
			return err
		}
	}
	pub := rows.Published{
		RepoKey: up.repoKey, Package: file.Package(), Version: file.Version, Path: p, SHA256: sum, Size: c.Size, Actor: c.Actor,
	}
	if ownFirst {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, up.shadowing.undetermined, up.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}

// joinVersion links the committed file to its version, writing the version with its first file (R-MVN-006): the package's first
// version claims it (R-AUTHZ-018), and its first own version, a file that joins a copy of an upstream's version included, asks the auto
// claim (R-REPO-023), whose outcome it returns. A POM becomes the version's lead and
// its facts the version's attributes when the version has no lead yet or the POM is a newer build's (R-MVN-008).
func (f *Format) joinVersion(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, pkg formats.PackageRef, up *upload) (claim string, ownFirst bool, err error) {
	file := up.file.File
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return "", false, err
	}
	var cur *formats.VersionRow
	for i := range live {
		if live[i].Version == file.Version {
			cur = &live[i]
		}
	}
	first := len(live) == 0
	ownFirst = formats.OwnVersions(live) == 0
	if ownFirst && up.shadowSkipped {
		// The last own version went away between the shadowing check and this commit: R-REPO-048 has not been asked.
		return "", false, retryLater(file.Package())
	}
	target := formats.Target{Package: file.Package(), Version: file.Version, Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return "", false, err
	}
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, file.Package())
		if err != nil {
			return "", false, err
		}
		claim = res.String()
	}
	if cur != nil {
		return claim, ownFirst, joinLive(ctx, tx, st, c, cur, up)
	}
	return claim, ownFirst, newVersion(ctx, tx, st, c, pkg, up)
}

// newVersion writes the version of a file whose version the repository does not hold: a POM is its lead with its facts, a main JAR's
// facts are its attributes, any other file is linked to it. The rows of the runtime and the dependencies its attributes declare are
// written with it (R-MVN-023).
func newVersion(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, pkg formats.PackageRef, up *upload) error {
	file := up.file.File
	nv := formats.NewVersion{Version: file.Version, DisplayVersion: file.Version, CreatedBy: c.Actor}
	pom := isPOM(up.file)
	switch {
	case pom:
		nv.LeadItem, nv.Attributes = &c.Item, up.facts
	case up.jar != nil:
		var err error
		if nv.Attributes, _, err = withJAR(nil, up.jar); err != nil {
			return err
		}
	}
	id, err := c.Packages.InsertVersion(ctx, pkg, nv)
	if err != nil {
		return err
	}
	if err := st.PutVersionFacts(ctx, tx, int64(id), nv.Attributes); err != nil {
		return err
	}
	if pom {
		return nil
	}
	return c.Packages.LinkItem(ctx, c.Item, id, false)
}

// joinLive links the committed file to its live version cur: a POM becomes its lead with its facts when the version has none or the POM is
// a newer build's (R-MVN-008) or the lead itself, read a second time, the main JAR's facts the version holds kept; a main JAR's plugin
// prefix, Java line and annotation processors join the version's facts (R-MVN-010, R-MVN-023). Changed attributes rewrite the version's
// rows of the runtime and the dependencies.
func joinLive(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, cur *formats.VersionRow, up *upload) error {
	lead := isPOM(up.file) && (cur.LeadItem == 0 || up.file.File.Build.Number > buildOf(cur.Attributes) || c.Reread && cur.LeadItem == c.Item.ID)
	if err := c.Packages.LinkItem(ctx, c.Item, cur.ID, lead); err != nil {
		return err
	}
	var attrs json.RawMessage
	var err error
	switch {
	case lead:
		attrs, err = withPOM(up.facts, cur.Attributes)
	case up.jar != nil:
		var changed bool
		if attrs, changed, err = withJAR(cur.Attributes, up.jar); !changed {
			return err
		}
	default:
		return nil
	}
	if err != nil {
		return err
	}
	if err := c.Packages.SetVersionAttributes(ctx, cur.ID, attrs); err != nil {
		return err
	}
	return st.PutVersionFacts(ctx, tx, int64(cur.ID), attrs)
}

func sum32(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}
