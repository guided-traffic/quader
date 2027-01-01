package oci

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// OnCommit runs in the transaction that wrote an item (R-OCI-007, R-OCI-013 step 8).
//
// The tag item of a push by tag is its lead: it creates the package row of the image name, claims the name, and creates the version
// of the tag (or leaves the version of a tag that moved where it is) and raises the revision. The manifest item, the companion of that
// push or the lead of a push by digest, records the manifest and what it names. Everything the push wrote commits together, so a tag
// item and a version row that disagree cannot be seen, and a manifest row exists exactly when its item does.
//
// A blob is a plain item: its commit (the finalize of an upload, a mount) writes no row of the format here. A manifest or a tag that
// reaches the repository any other way is refused: the only door is the protocol, and a raw deploy is refused earlier (R-OCI-001).
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	switch p := c.Payload.(type) {
	case *tagCommit:
		return f.commitTagItem(ctx, tx, c, p.pushed)
	case *manifestCommit:
		return f.commitManifestItem(ctx, tx, c, p.pushed)
	case *attestationCommit:
		return f.commitAttestationReferrer(ctx, tx, c, p)
	}
	if name, kind, tail, ok := splitLayout(c.Path.Path); ok && kind == dirTags && c.Replay && c.Digests.SHA256 != nil {
		var sum [32]byte
		copy(sum[:], c.Digests.SHA256)
		return f.commitTagItem(ctx, tx, c, &pushed{name: name, tag: tail, m: &manifest.Manifest{Digest: digestText(sum), Sum: sum}, linked: true, replay: true})
	} else if ok && kind == dirBlobs {
		// A blob is named by its digest: whatever commits one, an upload, a mount linking an item of another repository, a fill, holds
		// the bytes of the name, and an item whose name is no digest or whose commit carries no SHA-256 is refused (fail closed,
		// Q-OCI-113). A mount whose source is not an image blob of that digest is refused here, in the transaction (R-OCI-012).
		d := c.Digests.SHA256
		if len(d) != 32 || !ValidDigest(tail) || digestOf(d) != tail {
			return errs.E(errs.Conflict, errs.CodeConflict, "The content of a blob is not the content its digest names.")
		}
		// The one place every stored blob passes (R-OCI-040, Q-OCI-271): when a manifest of the name waits for this blob as its
		// configuration or as its chart's content layer (a remote's manifest is stored before its blobs, a mirror's and a download ahead's
		// blobs without a client's fetch), the read of it is queued in this transaction (Q-OCI-348).
		st, err := portOf(c.Data)
		if err != nil {
			return err
		}
		var sum [32]byte
		copy(sum[:], d)
		return st.QueueBlobReads(ctx, tx, c.Repo.ID, name, sum)
	}
	switch {
	case c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote:
		// The fill of a remote repository: the rows of a manifest fetched by digest are written from its inspection; those of a tag's
		// manifest were written by OnFill, and the alias item carries none (remote.go).
		return f.remoteCommit(ctx, tx, c)
	case c.Repo.Class == formats.Local && admitSeeded(c.Payload):
		return nil
	}
	return errs.E(errs.Conflict, errs.CodeConflict, "A repository of the format oci takes manifests and tags only through the registry protocol under /v2/.")
}

// retryShadow is the answer to a push that turned out to be the first of its name after the shadowing check was skipped: the last
// version of the name went away between the check and the commit (R-REPO-048).
func retryShadow(name string) error {
	return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
		name+" lost its last version while this push ran; try again.", errs.WithRetryAfter(time.Second))
}

func (f *Format) commitTagItem(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *pushed) error {
	// The package row lock first: the version, the claim and the reference check below read only after it, so a push racing a
	// deletion of the same tag sees the version or its absence, never neither.
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, p.name, p.name)
	if err != nil {
		return err
	}
	if p.linked {
		// The tag is linked to a manifest that was stored when the push began: it must still be, on a row held until this
		// transaction ends, or the tag would point at a manifest that is gone (the push then commits the manifest with the tag).
		// Manifest rows are removed only inside the transaction that deletes the manifest's item (the two callers of RemoveManifest, in
		// OnItemsRemoved), which is why holding the item row FOR SHARE keeps the row, and the references on it, in place as well.
		st, err := portOf(c.Data)
		if err != nil {
			return err
		}
		have, err := st.ExistingItems(ctx, tx, c.Repo.ID, []string{ManifestPath(p.name, p.m.Digest)})
		if err != nil {
			return err
		}
		if len(have) == 0 {
			return errs.E(errs.NotFound, errs.CodeNotFound, "The manifest the tag is linked to is not stored any more.")
		}
	}
	if IsAttachmentTag(p.tag) {
		// An attachment tag (the referrers tag, cosign's .sig, .att, .sbom) is stored and served as every tag and gets no version row:
		// it is in no version list, no count and no search (signatures.md R-SIG-024, Q-SIG-32). It is a write to the name, never a
		// publish or a claim, so the shadowing rule of a first version does not apply.
		if !p.replay {
			if err := c.Packages.Claim(ctx, formats.Target{Package: p.name, Path: TagPath(p.name, p.tag), Actions: []formats.Action{formats.ActionDeploy}},
				formats.OwnershipWrite{}); err != nil {
				return err
			}
		}
		_, _, err = c.Packages.BumpRevision(ctx, pkg)
		return err
	}
	if err := recordMoved(ctx, tx, c, p); err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first, ownFirst := len(live) == 0, formats.OwnVersions(live) == 0
	if ownFirst && p.shadowSkipped {
		return retryShadow(p.name)
	}
	var existing *formats.VersionRow
	for i := range live {
		if live[i].Version == p.tag {
			existing = &live[i]
		}
	}
	if existing != nil && !c.Replaced && existing.LeadItem != c.Item.ID {
		// A version whose tag item is gone is replaced by the one of this push.
		if err := c.Packages.TrashOrDeleteVersion(ctx, existing.ID, true); err != nil {
			return err
		}
		existing = nil
	}
	if p.replay {
		// The push claimed and published when it ran, and the backup or the journal of the name's ownership holds that: the replay gives
		// the tag its version again and no more.
		if existing == nil {
			if _, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: p.tag, DisplayVersion: p.tag, LeadItem: &c.Item, CreatedBy: c.Actor}); err != nil {
				return err
			}
		}
		return settleTag(ctx, tx, c, pkg, p)
	}
	// A tag that moved is a change by an owner or a writer and never a claim; a new tag publishes a version, and so does a push over a
	// copy of the upstream's tag, whose version is the repository's own from then on (R-REPO-023).
	copied := existing != nil && existing.Upstream
	if err := c.Packages.Claim(ctx, formats.Target{Package: p.name, Version: p.tag, Path: TagPath(p.name, p.tag), Actions: []formats.Action{formats.ActionDeploy}},
		formats.OwnershipWrite{Publish: existing == nil || copied, FirstVersion: first}); err != nil {
		return err
	}
	var claim string
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, p.name)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	switch {
	case copied:
		err = c.Packages.LinkItem(ctx, c.Item, existing.ID, true)
	case existing == nil:
		_, err = c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
			Version: p.tag, DisplayVersion: p.tag, LeadItem: &c.Item, CreatedBy: c.Actor,
		})
	}
	if err != nil {
		return err
	}
	if existing == nil || ownFirst {
		if err := recordPublished(ctx, tx, c, p, p.tag, claim, ownFirst); err != nil {
			return err
		}
	}
	return settleTag(ctx, tx, c, pkg, p)
}

// settleTag ends the commit of a tag that is a version: it records the charts the version depends on, as the tag's manifest names them
// (R-API-086, Q-OCI-13060), and raises the revision. A push by tag records its manifest after this item: putManifest then writes them.
func settleTag(ctx context.Context, tx formats.Tx, c formats.CommitEvent, pkg formats.PackageRef, p *pushed) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	if err := st.PutDependencies(ctx, tx, c.Repo.ID, p.name, p.tag, p.m.Sum); err != nil {
		return err
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
}

// recordMoved records the manifest a moved tag of a local repository named as an earlier image of the tag (R-OCI-058), with the
// principal of the push: the item store hands the replaced content's digest, read under the path's lock, so a concurrent move of the
// same tag records what this commit replaced and nothing else. The tag's version page lists it while the untagged retention keeps it.
func recordMoved(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *pushed) error {
	if !c.Replaced || c.Repo.Class != formats.Local || len(c.ReplacedSHA256) != len(p.m.Sum) {
		return nil
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	in := rows.TagReplaced{RepoID: c.Repo.ID, Name: p.name, Tag: p.tag, Actor: c.Actor}
	copy(in.Digest[:], c.ReplacedSHA256)
	return st.RecordTagReplaced(ctx, tx, in)
}

func (f *Format) commitManifestItem(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *pushed) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, p.name, p.name)
	if err != nil {
		return err
	}
	if c.Lead.ID == 0 {
		// A push by digest: this item is the lead, so the name is claimed and the first version checked here.
		live, err := c.Packages.Versions(ctx, pkg)
		if err != nil {
			return err
		}
		// The tag names this manifest already and only its item was gone (commitTag): the push gives the name nothing new.
		first, ownFirst := len(live) == 0, !p.again && ownVersions(live, "", p.m, p.layers) == 0
		if ownFirst && p.shadowSkipped {
			return retryShadow(p.name)
		}
		if err := c.Packages.Claim(ctx, formats.Target{Package: p.name, Path: ManifestPath(p.name, p.m.Digest), Actions: []formats.Action{formats.ActionDeploy}},
			formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
			return err
		}
		if ownFirst {
			res, err := c.Packages.AutoClaim(ctx, p.name)
			if err != nil {
				return err
			}
			// The first manifest of a name pushed by its digest (a child of an index, pushed before the index's tag) is the push the
			// shadowing check ran for: it is the name's first version for package.published (R-REPO-048).
			if err := recordPublished(ctx, tx, c, p, p.m.Digest, res.String(), true); err != nil {
				return err
			}
		}
	}
	return putManifest(ctx, tx, st, c.Packages, pkg, c.Repo.ID, p)
}

// putManifest writes the row of a manifest whose package row is locked.
func putManifest(ctx context.Context, tx formats.Tx, st Store, pw formats.PackageWriter, pkg formats.PackageRef, repoID int64, p *pushed) error {
	// The references again, on rows held against a removal: a blob or a child cannot go between the check and the row.
	if err := checkReferences(ctx, st, tx, repoID, p.name, p.m); err != nil {
		return err
	}
	in := manifestInput(repoID, p.name, p.m, p.config, p.cache, p.layers)
	in.ChartFiles, in.Receipt = p.chart, p.receipt
	if err := st.PutManifest(ctx, tx, in); err != nil {
		return err
	}
	if m := p.m.Config; m != nil && m.MediaType == manifest.MediaTypeHelmConfig {
		if err := st.PutDependencies(ctx, tx, repoID, p.name, "", p.m.Sum); err != nil {
			return err
		}
	}
	_, _, err := pw.BumpRevision(ctx, pkg)
	return err
}

// RecordStored writes the row of a stored manifest again that lost it (Q-OCI-362): read gives the bytes at a path, which are read as a push's
// body is, and write runs a transaction. It claims no name, publishes nothing and changes no file. The manifest's configuration and chart
// are read by the job PutManifest queues. In a local repository Quader's own attestation of an image is known by its content and marked
// again (isReceipt); a remote repository holds none of this installation's, only what its upstream lists.
func (f *Format) RecordStored(ctx context.Context, repo formats.RepoRef, path string, data any,
	read func(ctx context.Context, path string, limit int64) (body []byte, mediaType string, found bool, err error),
	write func(ctx context.Context, fn func(formats.Tx, formats.PackageWriter) error) error,
) error {
	name, kind, digest, ok := splitLayout(path)
	if !ok || kind != dirManifests {
		return errs.E(errs.Invalid, errs.CodeInvalid, path+" is no manifest.")
	}
	st, err := portOf(data)
	if err != nil {
		return err
	}
	body, mediaType, found, err := read(ctx, path, MaxManifestBytes)
	if err != nil || !found {
		return err
	}
	m, err := f.parseCharged(ctx, body, mediaType)
	if err != nil {
		return err
	}
	if m.Digest != digest {
		return errDigestInvalid("The stored manifest is " + m.Digest + ", not " + digest + ".")
	}
	return write(ctx, func(tx formats.Tx, pw formats.PackageWriter) error {
		pkg, _, err := pw.EnsureLocked(ctx, repo, name, name)
		if err != nil {
			return err
		}
		live, err := st.ExistingItems(ctx, tx, repo.ID, []string{path})
		if err != nil || len(live) == 0 {
			return err // removed meanwhile: nothing lacks its row
		}
		return putManifest(ctx, tx, st, pw, pkg, repo.ID, &pushed{name: name, m: m, receipt: repo.Class == formats.Local && isReceipt(m)})
	})
}

func portOf(data any) (Store, error) {
	st, ok := data.(Store)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The OCI data port is not bound.")
	}
	return st, nil
}

// manifestInput is the row of a parsed manifest and the references it names (R-OCI-007), with the facts of an image (R-OCI-040): the
// config and the layers in the manifest's order, the digest of an image's configuration, and what the reader read of it when the
// caller read it (facts nil: not read yet), and a Helm chart's content layer, whose README and values the caller sets when it read them
// (R-OCI-042, Q-OCI-348). The artifact type is the row's (manifest.RowArtifactType): a build cache's index is known
// by it as its image manifest is (R-OCI-053). cache is what the caller read of a build cache's config; a manifest whose bytes decide it and
// were not read is an image that names the config it waits for (Q-OCI-5740). layers is what the caller read of the layers; a manifest
// whose layers decide it and were not read is an artifact and an image that waits for them (R-SIG-063).
func manifestInput(repoID int64, name string, m *manifest.Manifest, facts []byte, cache manifest.CacheConfig, layers manifest.Layers) rows.ManifestInput {
	annotations, cut := m.RowAnnotations(manifest.MaxAnnotationBytes)
	in := rows.ManifestInput{Manifest: rows.Manifest{
		RepoID: repoID, Name: name, Digest: m.Sum, MediaType: m.MediaType, ArtifactType: manifest.RowArtifactType(m),
		Size: m.Size, ContentSize: m.ContentSize(), Annotations: annotations, AnnotationsCut: cut,
		Attachment: IsAttachment(m, layers), Image: IsImage(m, cache, layers), LayersUnread: layers == manifest.LayersUnread && waitsForLayers(m),
	}}
	if cache == manifest.CacheConfigUnread && waitsForCacheConfig(m) {
		if d, ok := manifest.ParseDigest(m.Config.Digest); ok {
			in.CacheConfigUnread = &d
		}
	}
	if m.Type == manifest.TypeImage && m.Config != nil {
		in.Blobs = manifest.ImageBlobs(m)
		if d, ok := manifest.ConfigDigest(m); ok {
			in.ConfigDigest = &d
			in.ConfigFacts = facts
		}
		if d, ok := manifest.ChartLayer(m); ok {
			in.ChartLayer = &d
		}
	}
	if m.Subject != nil {
		if s, ok := manifest.ParseDigest(m.Subject.Digest); ok {
			in.Subject = &s
		}
	}
	for _, r := range m.References() {
		target, ok := manifest.ParseDigest(r.Digest)
		if !ok {
			continue
		}
		ref := rows.Reference{Target: target, Kind: rows.KindBlob, Platform: r.Platform}
		if r.Kind == manifest.KindManifest {
			ref.Kind = rows.KindManifest
		}
		in.References = append(in.References, ref)
	}
	return in
}

// recordPublished records package.published of a version the push gave the name (a new tag, or the first manifest pushed by its
// digest), with the outcome of the name's auto claim and, for its first version, of the shadowing check (R-REPO-048): every format's
// publish carries them alike (audit.PublishGuards).
func recordPublished(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *pushed, version, claim string, first bool) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	in := rows.Published{
		RepoKey: c.Repo.Name.String(), Name: p.name, Version: version, Path: c.Path.Path, Size: c.Size, Actor: c.Actor, Claim: claim,
	}
	copy(in.SHA256[:], c.Digests.SHA256)
	if first {
		in.ShadowUndetermined = p.shadow.Undetermined
		for _, x := range p.shadow.Shadowed {
			in.Shadowed = append(in.Shadowed, rows.ShadowPair{Virtual: x.Virtual, Remote: x.Remote})
		}
	}
	return st.RecordPublished(ctx, tx, in)
}
