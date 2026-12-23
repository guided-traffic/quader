package npm

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/manifest"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
)

var _ formats.ItemsCopier = (*Format)(nil)

// OnItemsCopied implements formats.ItemsCopier (storage.md R-STOR-019, R-STOR-119, Q-NPM-97): a version copied into a local npm
// repository is stored there as a publish of the same tarball stores it, in the copy's transaction. The platform has linked the
// tarball and its provenance bundle to the source's blobs; the copier writes the target's rows from the source's row of
// npm_versions, the README's text included (R-NPM-051), and decides what a publish decides:
//
//   - the name is one a new package may take (R-NPM-002), and the look-alike rule of the target holds (npm_invalid_name);
//   - a version the target holds with the same tarball is the same copy again and changes nothing; with other bytes it is refused
//     (npm_version_exists), also when the request held overwrite, and a tombstoned number is refused (npm_version_unpublished,
//     R-NPM-008); a held version takes a provenance bundle it lacked and never another one;
//   - the package ownership of R-AUTHZ-018 and, for the first version of the name, the auto claim of R-REPO-023, as the caller of the
//     copy (Q-STOR-762); of a bundle that joins a held version the host decides it (Q-STOR-861);
//   - the dist-tags: latest moves to the version, unless the target's npm.latestGuard keeps it from moving backwards (Q-NPM-98,
//     Q-NPM-101).
//
// A copy writes no tombstone in the source: the version stays there. A move's tombstone is the source's removal hook's (R-NPM-008).
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	st, err := storeOf(e.Data)
	if err != nil {
		return err
	}
	n, err := name.ParseNew(e.TargetPackage)
	if err != nil {
		return err
	}
	lead, others := copiedLead(e)
	if lead == nil {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+"@"+e.Version+" has no tarball in the source; it is not copied.")
	}
	pkgName, version := n.String(), e.TargetVersion
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, pkgName, pkgName)
	if err != nil {
		return err
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.Version != version {
			continue
		}
		if !lead.Unchanged {
			return errs.E(errs.Conflict, errs.CodeNPMVersionExists, pkgName+"@"+version+" is published in the target already; a version is never accepted again with other bytes.")
		}
		return linkCopied(ctx, e, pkg, v.ID, others)
	}
	src, found, err := st.CopySource(ctx, tx, int64(e.SourceVersion.ID))
	if err != nil {
		return err
	}
	if !found {
		return undescribed(ctx, st, e)
	}
	return f.storeCopied(ctx, tx, st, e, copiedVersion{name: n, version: version, pkg: pkg, first: len(live) == 0, lead: lead, others: others, src: src})
}

// undescribed refuses a version the source holds no row of. A remote's cached version gets its row from the description in the background
// (R-NPM-050), whose read of the tarball the copy stores and does not repeat (Q-NPM-131). The refusal queues that description again in a
// transaction of its own, so that "in a moment" holds also after a job that ended after its attempts (Q-NPM-132), and says so with a code
// of its own, which the copy dialog answers with the copy offered again (Q-NPM-133). A local version gets its row with its publish: one
// without it is not copied.
func undescribed(ctx context.Context, st Store, e formats.CopyEvent) error {
	if e.Source.Class != formats.Remote {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+"@"+e.Version+" is not described in the source; it is not copied.")
	}
	if err := st.QueueDescribeAgain(ctx, e.Source.ID, e.Package); err != nil {
		return err
	}
	return errs.E(errs.Conflict, errs.CodeNotDescribedYet, e.Package+"@"+e.Version+" is not described in the source yet: a copy stores "+
		"what the remote reads of the cached tarball (its package.json and README) in the background. Copy it again in a moment.")
}

// copiedVersion is a version the copier stores in the target.
type copiedVersion struct {
	name    name.Name
	version string
	pkg     formats.PackageRef
	first   bool
	lead    *formats.CopiedItem
	others  []formats.CopiedItem
	src     rows.CopySource
}

// storeCopied writes the target's rows of a new version, as commitVersion writes those of a publish.
func (f *Format) storeCopied(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, c copiedVersion) error {
	pkgName := c.name.String()
	if err := f.claim(ctx, e.Packages, opPublish, pkgName, c.version, c.first); err != nil {
		return err
	}
	claim := ""
	if c.first {
		res, err := e.Packages.AutoClaim(ctx, pkgName)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	vid, err := e.Packages.InsertVersion(ctx, c.pkg, formats.NewVersion{
		Version: c.version, DisplayVersion: c.version, LeadItem: &c.lead.Target, CreatedBy: e.Actor,
	})
	if err != nil {
		return err
	}
	for _, it := range c.others {
		if err := e.Packages.LinkItem(ctx, it.Target, vid, false); err != nil {
			return err
		}
	}
	_, at, err := e.Packages.BumpRevision(ctx, c.pkg)
	if err != nil {
		return err
	}
	props := map[string]string{"npm.name": pkgName, "npm.version": c.version}
	if c.name.IsScoped() {
		props["npm.scope"] = "@" + c.name.Scope()
	}
	if err := e.Packages.SetProperties(ctx, c.lead.Target, props); err != nil {
		return err
	}
	stored, err := storedCopy(c.src, pkgName, c.version)
	if err != nil {
		return err
	}
	cur, err := st.Tags(ctx, tx, int64(c.pkg.ID))
	if err != nil {
		return err
	}
	// A copy carries no tag of a client: it tags as a publish under latest, with the target's latest guard (Q-NPM-98, Q-NPM-101).
	tags, out := tagAfterPublish(cur, "latest", c.version, settingsOf(e.TargetConfig).LatestGuard)
	return st.Publish(ctx, tx, rows.PublishInput{
		RepoID: e.Target.ID, PackageID: int64(c.pkg.ID), VersionID: int64(vid), ItemID: c.lead.Target.ID,
		Name: pkgName, NameFold: c.name.Fold(), Version: c.version,
		Manifest: stored, Integrity: c.src.Integrity, Shasum: c.src.Shasum, FileCount: c.src.FileCount, UnpackedSize: c.src.UnpackedSize,
		HasInstallScript: c.src.HasInstallScript, HasShrinkwrap: c.src.HasShrinkwrap, Readme: c.src.Readme, ReadmeFilename: c.src.ReadmeFilename,
		Tag: "latest", Tags: tags, LatestKept: out == tagGuarded, At: at, PublishedBy: e.Actor, Claim: claim,
		Audit:      rows.Audit{RepoKey: e.Target.Name.String(), Actor: rows.Actor{ID: e.Actor}},
		CopiedFrom: e.Source.Name.String(),
	})
}

// copiedLead splits a unit's items into the copy of the source version's lead, its tarball, and the other items of the version (its
// provenance bundle).
func copiedLead(e formats.CopyEvent) (*formats.CopiedItem, []formats.CopiedItem) {
	var lead *formats.CopiedItem
	var others []formats.CopiedItem
	for i, it := range e.Items {
		switch {
		case it.Source.ID == e.SourceVersion.LeadItem:
			lead = &e.Items[i]
		case it.Version == e.SourceVersion.ID:
			others = append(others, it)
		}
	}
	return lead, others
}

// linkCopied completes a version the target holds with the same tarball: a provenance bundle the copy brought that the target's
// version lacked is linked to it, and the package's revision moves so that its documents name it. One that
// replaced another is refused: a version takes its provenance with its publish and never again (Q-STOR-862).
func linkCopied(ctx context.Context, e formats.CopyEvent, pkg formats.PackageRef, v formats.VersionID, others []formats.CopiedItem) error {
	linked := false
	for _, it := range others {
		if it.Unchanged {
			continue
		}
		if it.Replaced != nil {
			return errs.E(errs.Conflict, errs.CodeNPMVersionExists, e.TargetPackage+"@"+e.TargetVersion+
				" is published in the target with another provenance bundle; a published version keeps the one it has.")
		}
		if err := e.Packages.LinkItem(ctx, it.Target, v, false); err != nil {
			return err
		}
		linked = true
	}
	if !linked {
		return nil
	}
	_, _, err := e.Packages.BumpRevision(ctx, pkg)
	return err
}

// storedCopy is the manifest the target stores: the source's, with the fields Quader sets taken from the source's row (Stored). A
// version a remote cached stores its upstream's entry, whose upstream dist.signatures and dist.attestations go; the publisher it
// names (_npmUser) stays.
func storedCopy(src rows.CopySource, pkgName, version string) ([]byte, error) {
	m, err := manifest.Parse(src.Manifest, manifest.DefaultLimits())
	if err != nil {
		return nil, err
	}
	publisher := ""
	if u, ok := m["_npmUser"].(map[string]any); ok {
		publisher, _ = u["name"].(string)
	}
	return json.Marshal(manifest.Stored(m, manifest.ServerFields{
		Name: pkgName, Version: version, Principal: publisher, Integrity: src.Integrity, Shasum: src.Shasum,
		FileCount: src.FileCount, UnpackedSize: src.UnpackedSize, HasInstallScript: src.HasInstallScript, HasShrinkwrap: src.HasShrinkwrap,
	}))
}
