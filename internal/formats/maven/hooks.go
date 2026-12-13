package maven

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
)

// OnCommit runs in the transaction that wrote a file of the layout (R-MVN-006). It takes the package's row lock, so that the checks after
// it run alone among the commits of the package: the file's bytes once (Q-MVN-6, another deploy may have stored the path meanwhile). It
// writes the version with its first file (claiming the package for its first version), makes a POM the version's lead with its facts
// when it is the newest build's (R-MVN-007, R-MVN-008), raises the package's revision, sets the file's properties (R-MVN-003) and records
// the file's row, its build's and package.published. A remote's fill is recorded by commitFill (R-MVN-014). Anything else is refused: a
// file enters a Maven repository through its deploy, the one through /files/ included, or a remote's fill, and a file that reached it any
// other way would be one no row names.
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
	sum := sum32(c.Digests.SHA256)
	if row, found, err := st.File(ctx, tx, c.Repo.ID, p); err != nil {
		return err
	} else if found && row.SHA256 != sum {
		return fileExists(p, true)
	}
	claim, first, err := f.joinVersion(ctx, c, pkg, up)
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
	}
	if err := st.PutFile(ctx, tx, row); err != nil {
		return err
	}
	if !file.Build.IsZero() {
		b := rows.Build{
			RepoID: c.Repo.ID, GroupID: file.GroupID, ArtifactID: file.ArtifactID, Version: file.Version,
			Number: file.Build.Number, Time: file.Build.Time, Uploader: c.Actor,
		}
		if err := st.PutBuild(ctx, tx, b); err != nil {
			return err
		}
	}
	pub := rows.Published{
		RepoKey: up.repoKey, Package: file.Package(), Version: file.Version, Path: p, SHA256: sum, Size: c.Size, Actor: c.Actor,
	}
	if first {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, up.shadowing.undetermined, up.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}

// joinVersion links the committed file to its version, writing the version with its first file (R-MVN-006): the package's first
// version claims it (R-AUTHZ-018) and asks the auto claim (R-REPO-023), whose outcome it returns. A POM becomes the version's lead and
// its facts the version's attributes when the version has no lead yet or the POM is a newer build's (R-MVN-008).
func (f *Format) joinVersion(ctx context.Context, c formats.CommitEvent, pkg formats.PackageRef, up *upload) (claim string, first bool, err error) {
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
	first = len(live) == 0
	if first && up.shadowSkipped {
		// The last version went away between the shadowing check and this commit: R-REPO-048 has not been asked.
		return "", false, retryLater(file.Package())
	}
	target := formats.Target{Package: file.Package(), Version: file.Version, Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return "", false, err
	}
	pom := isPOM(up.file)
	if cur != nil {
		return "", false, joinLive(ctx, c, cur, up, pom)
	}
	if first {
		res, err := c.Packages.AutoClaim(ctx, file.Package())
		if err != nil {
			return "", false, err
		}
		claim = res.String()
	}
	nv := formats.NewVersion{Version: file.Version, DisplayVersion: file.Version, CreatedBy: c.Actor}
	switch {
	case pom:
		nv.LeadItem, nv.Attributes = &c.Item, up.facts
	case up.plugin != nil:
		if nv.Attributes, _, err = withPlugin(nil, up.plugin); err != nil {
			return "", false, err
		}
	}
	id, err := c.Packages.InsertVersion(ctx, pkg, nv)
	if err != nil || pom {
		return claim, first, err
	}
	return claim, first, c.Packages.LinkItem(ctx, c.Item, id, false)
}

// joinLive links the committed file to its live version cur: a POM becomes its lead with its facts when the version has none or the POM
// is a newer build's (R-MVN-008), the plugin facts the version holds kept; a main JAR's plugin descriptor joins the version's facts
// (R-MVN-010).
func joinLive(ctx context.Context, c formats.CommitEvent, cur *formats.VersionRow, up *upload, pom bool) error {
	lead := pom && (cur.LeadItem == 0 || up.file.File.Build.Number > buildOf(cur.Attributes))
	if err := c.Packages.LinkItem(ctx, c.Item, cur.ID, lead); err != nil {
		return err
	}
	var attrs json.RawMessage
	var err error
	switch {
	case lead:
		attrs, err = withPOM(up.facts, cur.Attributes)
	case up.plugin != nil:
		var changed bool
		if attrs, changed, err = withPlugin(cur.Attributes, up.plugin); !changed {
			return err
		}
	default:
		return nil
	}
	if err != nil {
		return err
	}
	return c.Packages.SetVersionAttributes(ctx, cur.ID, attrs)
}

func sum32(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}
