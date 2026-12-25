package ollama

import (
	"context"
	"encoding/hex"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

// OnCommit runs in the transaction that wrote an item (R-OLL-005, R-OLL-009).
//
// The tag item of a push by tag is its lead: it creates the package row of the name, claims the name, creates the version of the tag (or
// leaves the version of a tag that moved where it is) and raises the revision. The manifest item, the companion of that push or the lead
// of a push by digest, records the manifest and what it names, and for a list each child's row with the child's own references
// (Q-OLL-8). Everything the push wrote commits together, so a tag item and a version row that disagree cannot be seen.
//
// A blob is a plain item: an upload or a mount writes no row here, and an item under _blobs whose content is not the digest its name
// says is refused. A manifest or a tag that reaches the repository any other way is refused: the only doors are the registry protocol and
// a backup's replay, which links a tag to a manifest the repository holds (CommitEvent.Replay, Q-OLL-77).
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	switch p := c.Payload.(type) {
	case *tagCommit:
		return f.commitTagItem(ctx, tx, c, p.pushed)
	case *manifestCommit:
		return f.commitManifestItem(ctx, tx, c, p.pushed)
	}
	name, kind, tail, ok := splitLayout(c.Path.Path)
	if ok && c.Replay && len(c.Digests.SHA256) == 32 {
		m := &Manifest{Digest: digestOf(c.Digests.SHA256), Sum: [32]byte(c.Digests.SHA256)}
		switch {
		case kind == dirTags && tail != "":
			return f.commitTagItem(ctx, tx, c, &pushed{name: name, tag: tail, m: m, linked: true, replay: true})
		case kind == dirManifests && tail == m.Digest:
			return f.storedAgain(ctx, tx, c, name, m)
		}
	}
	if ok && kind == dirBlobs {
		d := c.Digests.SHA256
		if len(d) != 32 || !ValidDigest(tail) || digestOf(d) != tail {
			return errs.E(errs.Conflict, errs.CodeConflict, "The content of a blob is not the content its digest names.")
		}
		if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
			return f.remoteCommit(ctx, tx, c) // a list's child, read by InspectFill, records its row (Q-OLL-8)
		}
		return nil
	}
	if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
		// The fill of a remote: the rows of a manifest by digest come from its inspection; those of a tag's manifest were written by
		// OnFill, and the alias item carries none (remote.go).
		return f.remoteCommit(ctx, tx, c)
	}
	return errs.E(errs.Conflict, errs.CodeConflict, "A repository of the format ollama takes models and tags only through the registry protocol below v2/.")
}

// retryShadow is the answer to a push that turned out to be the first of its name after the shadowing check was skipped: the last
// version of the name went away between the check and the commit (R-REPO-048).
func retryShadow(name string) error {
	return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
		name+" lost its last version while this push ran; try again.", errs.WithRetryAfter(time.Second))
}

func (f *Format) commitTagItem(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *pushed) error {
	// The package row lock first: the version, the claim and the reference check read only after it, so a push racing a removal of the
	// same tag sees the version or its absence, never neither.
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, p.name, p.name)
	if err != nil {
		return err
	}
	if p.linked {
		// The tag is linked to a manifest that was stored when the push began: it must still be, on a row held until this transaction
		// ends, or the tag would name a manifest that is gone (the push then commits the manifest with the tag).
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
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first, ownFirst := len(live) == 0, formats.OwnVersions(live) == 0
	if ownFirst && p.shadowSkipped && !p.replay {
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
		// The push claimed and published when it ran: the replay gives the tag its version again and no more.
		if existing == nil {
			if _, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: p.tag, DisplayVersion: p.tag, LeadItem: &c.Item, CreatedBy: c.Actor}); err != nil {
				return err
			}
		}
		_, _, err = c.Packages.BumpRevision(ctx, pkg)
		return err
	}
	// A tag that moved is a change by an owner or a writer and never a claim; a new tag publishes a version, and so does a push over a
	// copy of the upstream's tag, whose version is the repository's own from then on (R-REPO-023).
	copied := existing != nil && existing.Upstream
	target := formats.Target{Package: p.name, Version: p.tag, Path: TagPath(p.name, p.tag), Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: existing == nil || copied, FirstVersion: first}); err != nil {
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
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
}

// storedAgain takes the manifest item a backup's replay stores from the blob a list's child is (formats.PointedFile.Twin): the name records
// the model already, and everything it names must be stored.
func (f *Format) storedAgain(ctx context.Context, tx formats.Tx, c formats.CommitEvent, name string, m *Manifest) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
	if err != nil {
		return err
	}
	if known, err := st.HasManifest(ctx, tx, c.Repo.ID, name, m.Sum); err != nil {
		return err
	} else if !known {
		return errs.E(errs.NotFound, errs.CodeNotFound, name+" records no model "+m.Digest+".")
	}
	file := formats.NamedFile{Path: c.Path.Path, SHA256: hex.EncodeToString(c.Digests.SHA256)}
	if err := f.wholeWith(ctx, tx, st, c.Repo, []formats.NamedFile{file}); err != nil {
		return err
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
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
		// A push by digest: this item is the lead, so the name is claimed here. A manifest by digest is no version: only a tag is.
		live, err := c.Packages.Versions(ctx, pkg)
		if err != nil {
			return err
		}
		// The tag names this manifest already and only its item was gone (commitTag): the push gives the name nothing new.
		first, ownFirst := len(live) == 0, !p.again && formats.OwnVersions(live) == 0
		if ownFirst && p.shadowSkipped {
			return retryShadow(p.name)
		}
		if err := c.Packages.Claim(ctx, formats.Target{Package: p.name, Path: ManifestPath(p.name, p.m.Digest), Actions: []formats.Action{formats.ActionDeploy}},
			formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
			return err
		}
		if ownFirst {
			if _, err := c.Packages.AutoClaim(ctx, p.name); err != nil {
				return err
			}
		}
	}
	return putManifest(ctx, tx, st, c.Packages, pkg, c.Repo.ID, p)
}

// putManifest writes the rows of a manifest and of its children, whose package row is locked.
func putManifest(ctx context.Context, tx formats.Tx, st Store, pw formats.PackageWriter, pkg formats.PackageRef, repoID int64, p *pushed) error {
	// The references again, on rows held against a removal: a blob or a child cannot go between the check and the row.
	if err := checkReferences(ctx, st, tx, repoID, p.name, p.refs); err != nil {
		return err
	}
	// A child's row first: the list's references name it, and its own references hold its blobs (Q-OLL-8).
	for _, child := range p.children {
		if err := st.PutManifest(ctx, tx, manifestInput(repoID, p.name, child)); err != nil {
			return err
		}
	}
	if err := st.PutManifest(ctx, tx, manifestInput(repoID, p.name, p.m)); err != nil {
		return err
	}
	_, _, err := pw.BumpRevision(ctx, pkg)
	return err
}

// RecordStored writes the rows of a stored model or list again that lost them (formats/oci.md Q-OCI-362): read gives the bytes at a path,
// which are read as a push's body is, and write runs a transaction. A list's child is the blob of its digest (Q-OLL-8). It claims no name,
// publishes nothing and changes no file.
func (f *Format) RecordStored(ctx context.Context, repo formats.RepoRef, path string, data any,
	read func(ctx context.Context, path string, limit int64) (body []byte, mediaType string, found bool, err error),
	write func(ctx context.Context, fn func(formats.Tx, formats.PackageWriter) error) error,
) error {
	name, kind, digest, ok := splitLayout(path)
	if !ok || kind != dirManifests && kind != dirBlobs {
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
	if kind == dirBlobs {
		mediaType = TypeModel
	}
	m, err := parseCharged(ctx, body, mediaType)
	if err != nil {
		return err
	}
	if m.Digest != digest {
		return errDigestInvalid("The stored manifest is " + m.Digest + ", not " + digest + ".")
	}
	c, err := readContents(ctx, name, m, pushBounds, func(ctx context.Context, path string) ([]byte, bool, error) {
		child, _, found, err := read(ctx, path, MaxManifestBytes)
		return child, found, err
	})
	if err != nil {
		return err
	}
	defer c.release()
	return write(ctx, func(tx formats.Tx, pw formats.PackageWriter) error {
		pkg, _, err := pw.EnsureLocked(ctx, repo, name, name)
		if err != nil {
			return err
		}
		live, err := st.ExistingItems(ctx, tx, repo.ID, []string{path})
		if err != nil || len(live) == 0 {
			return err // removed meanwhile: nothing lacks its row
		}
		return putManifest(ctx, tx, st, pw, pkg, repo.ID, &pushed{name: name, m: m, contents: c})
	})
}

// manifestInput is the row of a parsed manifest and what it names: a model's config and layers as blob, a list's children as child with
// the runner and the format the list names.
func manifestInput(repoID int64, name string, m *Manifest) rows.ManifestInput {
	in := rows.ManifestInput{Manifest: rows.Manifest{
		RepoID: repoID, Name: name, Digest: m.Sum, MediaType: m.MediaType, Size: m.Size, ContentSize: m.ContentSize(),
	}}
	if m.IsList() {
		seen := map[[32]byte]bool{}
		for _, c := range m.Children {
			if seen[c.Sum] {
				continue
			}
			seen[c.Sum] = true
			in.References = append(in.References, rows.Reference{Target: c.Sum, Kind: rows.KindChild, Runner: c.Runner, Format: c.Format})
		}
		return in
	}
	for _, d := range m.Blobs() {
		in.References = append(in.References, rows.Reference{Target: d.Sum, Kind: rows.KindBlob})
	}
	return in
}

// recordPublished records package.published of a version the push gave the name (a new tag), with the outcome of the name's auto claim
// and, for its first version, of the shadowing check (R-REPO-048), as every format's publish carries them.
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
