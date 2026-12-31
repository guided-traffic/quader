package maven

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
)

var _ formats.ItemsCopier = (*Format)(nil)

// copiedFile is a file of a copied version: the item and its path of the layout.
type copiedFile struct {
	it formats.CopiedItem
	lp layout.Path
}

// OnItemsCopied implements formats.ItemsCopier (formats/maven.md R-MVN-011, R-MVN-025, storage.md R-STOR-019, R-STOR-119): a version
// copied into a local Maven repository is stored there as a deploy of the same files stores it, in the copy's transaction. Maven names no
// closure: the unit is every file linked to the source's version, each build of a snapshot version and each `.asc` included, at its own
// path, and the platform refuses a rename (422 rename_not_supported: the coordinates are inside the POM). The platform has linked the
// files to the source's blobs; the copier writes what a deploy writes:
//
//   - a version of the kind the target's maven.versionPolicy does not take is refused with version_policy (R-MVN-005, Q-MVN-850);
//   - a path the target holds or held with other bytes is refused with maven_file_exists, a holder of overwrite included: a Maven file
//     never changes, and a removed file's tombstone takes its own bytes alone (Q-MVN-6, R-MVN-013);
//   - a new version takes the source's facts and its lead POM, claimed for the caller as a deploy's first file claims it (Q-STOR-762);
//     a version the target holds takes the files it lacks, as a deploy of them joins it, and the same files again change nothing
//     (Q-MVN-47);
//   - each new file's row and its build's row, whose uploader is the copy's caller, and package.published with the source repository.
//
// No document is written: maven-metadata.xml and every checksum file are computed from the rows and the blobs' digests at each read
// (R-MVN-010, R-MVN-012). A copy leaves the source as it was; a move's removal leaves the source's tombstones (R-MVN-013).
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	if err := policyRefusal(e.TargetConfig, e.TargetPackage, e.TargetVersion); err != nil {
		return err
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	files, err := copiedFiles(e)
	if err != nil {
		return err
	}
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, e.TargetPackage, e.TargetPackage)
	if err != nil {
		return err
	}
	fresh, err := freshFiles(ctx, tx, st, e.Target.ID, files)
	if err != nil {
		return err
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	var cur *formats.VersionRow
	for i := range live {
		if live[i].Version == e.TargetVersion {
			cur = &live[i]
		}
	}
	if cur != nil && len(fresh) == 0 {
		return nil // the same files again
	}
	claim, err := f.copiedVersion(ctx, tx, st, e, pkg, cur, files, len(live) == 0)
	if err != nil {
		return err
	}
	if err := putCopied(ctx, tx, st, e, fresh); err != nil {
		return err
	}
	if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
		return err
	}
	for i, c := range fresh {
		pub := rows.Published{
			RepoKey: e.Target.Name.String(), Package: e.TargetPackage, Version: e.TargetVersion, Path: c.it.Target.Path,
			SHA256: sum32(c.it.SHA256), Size: c.it.Size, Actor: e.Actor, CopiedFrom: e.Source.Name.String(),
		}
		if i == 0 {
			pub.Claim = claim
		}
		if err := st.RecordPublished(ctx, tx, pub); err != nil {
			return err
		}
	}
	return nil
}

// copiedFiles reads the unit's items as files of the copied version; an item that is no such file refuses the unit, as a deploy refuses
// a path outside the layout.
func copiedFiles(e formats.CopyEvent) ([]copiedFile, error) {
	out := make([]copiedFile, 0, len(e.Items))
	for _, it := range e.Items {
		lp, err := layout.Parse(it.Target.Path)
		if err != nil || lp.Kind != layout.KindFile || lp.Checksum != "" || lp.File.Package() != e.TargetPackage || lp.File.Version != e.TargetVersion {
			return nil, errs.E(errs.Conflict, errs.CodeConflict, it.Target.Path+" is no file of "+e.TargetPackage+":"+e.TargetVersion+"; the version is not copied.")
		}
		out = append(out, copiedFile{it: it, lp: lp})
	}
	if len(out) == 0 {
		return nil, errs.E(errs.Conflict, errs.CodeConflict, e.Package+":"+e.Version+" has no file in the source; it is not copied.")
	}
	return out, nil
}

// freshFiles are the files the target did not hold at their paths: each must find its path free or its own tombstone (Q-MVN-6). A path
// whose row holds other bytes is refused, live (an overwrite by a copy) or removed.
func freshFiles(ctx context.Context, tx formats.Tx, st Store, repoID int64, files []copiedFile) ([]copiedFile, error) {
	var out []copiedFile
	for _, c := range files {
		if c.it.Unchanged {
			continue
		}
		p := c.lp.String()
		row, found, err := st.File(ctx, tx, repoID, p)
		if err != nil {
			return nil, err
		}
		if found && row.SHA256 != sum32(c.it.SHA256) {
			return nil, fileExists(p, row.Removed)
		}
		out = append(out, c)
	}
	return out, nil
}

// copiedVersion gives the copied files their version: the package ownership of a deploy for the caller, then a new version from the
// source's row, or the files joined to the version the target holds. It returns the outcome of the first version's auto claim.
func (f *Format) copiedVersion(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, pkg formats.PackageRef, cur *formats.VersionRow, files []copiedFile, first bool) (string, error) {
	lead := leadOf(e, files)
	path := files[0].it.Target.Path
	if lead != nil {
		path = lead.it.Target.Path
	}
	target := formats.Target{Package: e.TargetPackage, Version: e.TargetVersion, Path: path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := e.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return "", err
	}
	if cur != nil {
		return "", joinCopied(ctx, tx, st, e, cur, files, lead)
	}
	claim := ""
	if first {
		res, err := e.Packages.AutoClaim(ctx, e.TargetPackage)
		if err != nil {
			return "", err
		}
		claim = res.String()
	}
	display := e.SourceVersion.DisplayVersion
	if display == "" {
		display = e.TargetVersion
	}
	nv := formats.NewVersion{Version: e.TargetVersion, DisplayVersion: display, Attributes: e.SourceVersion.Attributes, CreatedBy: e.Actor}
	if lead != nil {
		nv.LeadItem = &lead.it.Target
	}
	id, err := e.Packages.InsertVersion(ctx, pkg, nv)
	if err != nil {
		return "", err
	}
	if err := st.PutVersionFacts(ctx, tx, int64(id), nv.Attributes); err != nil {
		return "", err
	}
	for _, c := range files {
		if c.it.Source.ID == e.SourceVersion.LeadItem {
			continue
		}
		if err := e.Packages.LinkItem(ctx, c.it.Target, id, false); err != nil {
			return "", err
		}
	}
	return claim, nil
}

// leadOf is the copy of the source version's lead, its newest build's POM; nil for a version that has none (a remote's JAR fetched
// without its POM).
func leadOf(e formats.CopyEvent, files []copiedFile) *copiedFile {
	for i := range files {
		if e.SourceVersion.LeadItem != 0 && files[i].it.Source.ID == e.SourceVersion.LeadItem {
			return &files[i]
		}
	}
	return nil
}

// joinCopied links the files the target lacked to its version cur (Q-MVN-47), as a deploy of each joins it: the copied lead POM leads
// the version when the version has none or the POM is a newer build's (R-MVN-008), and the version's facts take the source's where a
// deploy of the same files would take them (mergedFacts).
func joinCopied(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, cur *formats.VersionRow, files []copiedFile, lead *copiedFile) error {
	moves := lead != nil && !lead.it.Unchanged && (cur.LeadItem == 0 || buildOf(e.SourceVersion.Attributes) > buildOf(cur.Attributes))
	for i := range files {
		c := &files[i]
		if c.it.Unchanged {
			continue
		}
		if err := e.Packages.LinkItem(ctx, c.it.Target, cur.ID, moves && c == lead); err != nil {
			return err
		}
	}
	attrs, changed, err := mergedFacts(cur.Attributes, e.SourceVersion.Attributes, moves)
	if err != nil || !changed {
		return err
	}
	if err := e.Packages.SetVersionAttributes(ctx, cur.ID, attrs); err != nil {
		return err
	}
	return st.PutVersionFacts(ctx, tx, int64(cur.ID), attrs)
}

// mergedFacts is the facts of a version the target holds after a copy joined files to it: the source's POM facts when its POM leads now
// (pom), and the source's plugin prefix, Java line and annotation processors where their build is not older than the held ones' (withPOM
// and withJAR's rule). changed is false when nothing changes.
func mergedFacts(held, src json.RawMessage, pom bool) (json.RawMessage, bool, error) {
	if len(src) == 0 {
		return held, false, nil
	}
	var fx, s facts
	if len(held) > 0 {
		if err := json.Unmarshal(held, &fx); err != nil {
			return nil, false, err
		}
	}
	if err := json.Unmarshal(src, &s); err != nil {
		return nil, false, err
	}
	before, err := json.Marshal(fx)
	if err != nil {
		return nil, false, err
	}
	if pom {
		kept := fx
		fx = s
		fx.GoalPrefix, fx.PluginName, fx.PluginBuild, fx.Java, fx.JavaBuild = kept.GoalPrefix, kept.PluginName, kept.PluginBuild, kept.Java, kept.JavaBuild
		fx.Processors, fx.ProcessorsBuild = kept.Processors, kept.ProcessorsBuild
	}
	if s.GoalPrefix != "" && (fx.GoalPrefix == "" || s.PluginBuild >= fx.PluginBuild) {
		fx.GoalPrefix, fx.PluginName, fx.PluginBuild = s.GoalPrefix, s.PluginName, s.PluginBuild
	}
	if s.Java != "" && (fx.Java == "" || s.JavaBuild >= fx.JavaBuild) {
		fx.Java, fx.JavaBuild = s.Java, s.JavaBuild
	}
	if s.Java != "" || len(s.Processors) > 0 {
		takeProcessors(&fx, s.Processors, max(s.ProcessorsBuild, s.JavaBuild))
	}
	after, err := json.Marshal(fx)
	if err != nil {
		return nil, false, err
	}
	return after, !bytes.Equal(before, after), nil
}

// putCopied records the rows of the new files and of their builds in the target, as a deploy records them (R-MVN-006, R-MVN-008): a
// tombstone of the same bytes is live again. The archetype's mark is the source row's (R-MVN-4900): a copy reads no JAR. A build's row is the copy's when the target has none, never marked stamped; a recorded build
// stays as it is.
func putCopied(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, fresh []copiedFile) error {
	for _, c := range fresh {
		file := c.lp.File
		ext := file.Extension
		if c.lp.Signature {
			ext += ".asc"
		}
		src, _, err := st.File(ctx, tx, e.Source.ID, c.it.Source.Path)
		if err != nil {
			return err
		}
		row := rows.File{
			RepoID: e.Target.ID, Path: c.lp.String(), GroupID: file.GroupID, ArtifactID: file.ArtifactID, Version: file.Version,
			BuildNumber: file.Build.Number, BuildTime: file.Build.Time, Classifier: file.Classifier, Extension: ext, SHA256: sum32(c.it.SHA256),
			Archetype: src.Archetype,
		}
		if err := st.PutFile(ctx, tx, row); err != nil {
			return err
		}
		if file.Build.IsZero() {
			continue
		}
		// A copied build is never open: a base-version deploy to the target opens a build of its own above it (R-MVN-028).
		b := rows.Build{
			RepoID: e.Target.ID, GroupID: file.GroupID, ArtifactID: file.ArtifactID, Version: file.Version,
			Number: file.Build.Number, Time: file.Build.Time, Uploader: e.Actor, Stamped: false,
		}
		if err := st.PutBuild(ctx, tx, b); err != nil {
			return err
		}
	}
	return nil
}
