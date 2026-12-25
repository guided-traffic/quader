package conan

import (
	"context"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
)

// The payloads that travel from an upload through the item store to OnCommit.
type (
	// pendingFile is a file of a revision whose manifest has not arrived.
	pendingFile struct{ l location }
	// metadataFile is a file below metadata/ of a complete revision.
	metadataFile struct{ l location }
	// completion is the manifest of a revision whose checks passed.
	completion struct {
		l       location
		repoKey string
		// checked are the files the checks read, by their path in the revision, with their SHA-256.
		checked map[string][32]byte
		// conaninfo is a package revision's conaninfo.txt; nil for a recipe revision.
		conaninfo []byte
		// recipe is the facts of a recipe revision's conanfile.py (Q-CONAN-63); nil for a package revision and a recipe without facts.
		recipe        []byte
		shadowing     shadowing
		shadowSkipped bool
	}
)

// OnCommit runs in the transaction that wrote a file (R-CONAN-011 to R-CONAN-013). Each kind of file locks the revision's row, so that the
// commits of one revision decide one after the other; one that joins a version locks the package's row before it. A remote's fetched file is
// commitFill's. Anything else that is no upload is refused: a file that reached a Conan repository any other way would be one of no
// revision.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
		return commitFill(ctx, tx, st, c)
	}
	switch p := c.Payload.(type) {
	case *pendingFile:
		return commitPending(ctx, tx, st, c, p.l)
	case *metadataFile:
		return commitMetadata(ctx, tx, st, c, p.l)
	case *completion:
		return commitRevision(ctx, tx, st, c, p)
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"A file reaches a Conan repository through conan upload; a write of another kind is not accepted.")
}

// commitPending records a pending file. The package has no row for it: a name is taken when a revision of it completes.
func commitPending(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, l location) error {
	r, err := st.TakeRevision(ctx, tx, l.key(c.Repo.ID))
	if err != nil {
		return err
	}
	if r.Held {
		return errMoved
	}
	return st.PutFile(ctx, tx, r.ID, c.Item.ID, l.file)
}

// commitMetadata records a metadata file of a complete revision and links it to the version, for who may write the package
// (R-AUTHZ-018).
func commitMetadata(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, l location) error {
	pkg, live, err := lockPackage(ctx, c, l)
	if err != nil {
		return err
	}
	r, err := st.TakeRevision(ctx, tx, l.key(c.Repo.ID))
	if err != nil {
		return err
	}
	v, found := versionOf(live, l)
	if !r.Held || !found {
		return errMoved
	}
	target := formats.Target{
		Package: l.ref.Name, Version: l.ref.VersionText(), Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy},
	}
	// A metadata file is a write by an owner or a writer, no publish: a copy of an upstream's version stays the upstream's beside it.
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
		return err
	}
	if err := st.PutFile(ctx, tx, r.ID, c.Item.ID, l.file); err != nil {
		return err
	}
	if err := c.Packages.LinkItem(ctx, c.Item, v, false); err != nil {
		return err
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
}

// commitRevision completes a revision (R-CONAN-012): under the locks it holds the revision to the files the checks read, writes the
// version with its first recipe revision (claiming the package for its first version) or joins it, links every file of the revision to
// it, with conanfile.py of the recipe revision, now the newest, as the lead (Q-CONAN-42), and completes the row at the time the package's
// lock gives, so that the times of a package's revisions are in the order of their commits on every replica (Q-CONAN-45).
func commitRevision(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, p *completion) error {
	pkg, live, err := lockPackage(ctx, c, p.l)
	if err != nil {
		return err
	}
	key := p.l.key(c.Repo.ID)
	if !p.l.isRecipe() {
		if r, found, err := st.Revision(ctx, tx, key.Recipe()); err != nil {
			return err
		} else if !found || !r.Held {
			return noRecipe()
		}
	}
	r, err := st.TakeRevision(ctx, tx, key)
	if err != nil {
		return err
	}
	if r.Held {
		return errMoved
	}
	files, err := st.Files(ctx, tx, r.ID)
	if err != nil {
		return err
	}
	files = slices.DeleteFunc(files, func(f rows.File) bool { return f.Path == manifest.FileName })
	if !sameFiles(files, p.checked) {
		return errMoved
	}
	if err := st.PutFile(ctx, tx, r.ID, c.Item.ID, manifest.FileName); err != nil {
		return err
	}
	files = append(files, rows.File{
		ItemID: c.Item.ID, Path: manifest.FileName, Stored: c.Path.Path, SHA256: [32]byte(c.Digests.SHA256), Size: c.Size,
	})
	pub := rows.Published{RepoKey: p.repoKey, Key: key, Files: files, Actor: c.Actor}
	ch := &change{ctx: ctx, tx: tx, st: st, repo: c.Repo, packages: c.Packages, ref: p.l.reference(), pkg: pkg}
	v, err := joinVersion(ch, c, p, live, &pub)
	if err != nil {
		return err
	}
	_, at, err := c.Packages.BumpRevision(ctx, pkg)
	if err != nil {
		return err
	}
	if err := st.Complete(ctx, tx, r.ID, at, p.conaninfo, p.recipe); err != nil {
		return err
	}
	if p.l.isRecipe() {
		// The newest recipe revision is this one now: the version requires what its recipe does (R-API-086).
		if err := st.PutDependencies(ctx, tx, int64(v)); err != nil {
			return err
		}
	}
	return st.RecordPublished(ctx, tx, pub)
}

// lockPackage locks the package's row and reads its live versions.
func lockPackage(ctx context.Context, c formats.CommitEvent, l location) (formats.PackageRef, []formats.VersionRow, error) {
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, l.ref.Name, l.ref.Name)
	if err != nil {
		return formats.PackageRef{}, nil, err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	return pkg, live, err
}

// versionOf is the live version a revision of the reference belongs to.
func versionOf(live []formats.VersionRow, l location) (formats.VersionID, bool) {
	text := l.ref.VersionText()
	i := slices.IndexFunc(live, func(v formats.VersionRow) bool { return v.Version == text })
	if i < 0 {
		return 0, false
	}
	return live[i].ID, true
}

// sameFiles reports whether the revision holds the files the checks read and no other but metadata files, which no check reads.
func sameFiles(files []rows.File, checked map[string][32]byte) bool {
	n := 0
	for _, f := range files {
		if isMetadata(f.Path) {
			continue
		}
		if sum, ok := checked[f.Path]; !ok || sum != f.SHA256 {
			return false
		}
		n++
	}
	return n == len(checked)
}

// joinVersion links the files of a completed revision to the version of its reference, which the first recipe revision creates, and notes
// in pub what guarded a package's first own version.
func joinVersion(ch *change, c formats.CommitEvent, p *completion, live []formats.VersionRow, pub *rows.Published) (formats.VersionID, error) {
	ctx, first, ownFirst := ch.ctx, len(live) == 0, formats.OwnVersions(live) == 0
	if ownFirst && p.shadowSkipped {
		// The last own version went away between the shadowing check and this commit: R-REPO-048 has not been asked. The client retries.
		return 0, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			p.l.ref.Name+" lost its last version while this upload ran; try again.", errs.WithRetryAfter(time.Second))
	}
	target := formats.Target{
		Package: p.l.ref.Name, Version: p.l.ref.VersionText(), Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy},
	}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return 0, err
	}
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, p.l.ref.Name)
		if err != nil {
			return 0, err
		}
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = res.String(), p.shadowing.undetermined, p.shadowing.shadowed
	}
	return ch.link(p.l, pub.Files, live, c.Actor)
}

// link links the files of a completed revision to the version of its reference, conanfile.py of a recipe revision as its lead, and returns
// the version.
func (c *change) link(l location, files []rows.File, live []formats.VersionRow, actor string) (formats.VersionID, error) {
	item := func(f rows.File) formats.ItemRef { return formats.ItemRef{ID: f.ItemID, Repo: c.repo, Path: f.Stored} }
	lead := -1
	if l.isRecipe() {
		lead = slices.IndexFunc(files, func(f rows.File) bool { return f.Path == l.named() })
	}
	if _, found := versionOf(live, l); !found && lead < 0 {
		// A recipe revision the repository holds has its version; without it the binary has nothing to join.
		return 0, noRecipe()
	}
	first := formats.ItemRef{}
	if lead >= 0 {
		first = item(files[lead])
	}
	v, err := c.version(live, first, actor)
	if err != nil {
		return 0, err
	}
	for i, f := range files {
		if err := c.packages.LinkItem(c.ctx, item(f), v, i == lead); err != nil {
			return 0, err
		}
	}
	return v, nil
}

// ServeCheck refuses a pending file of a local repository on every route, /files/ included (R-CONAN-014): a revision that is not complete
// has no file to download.
func (f *Format) ServeCheck(ctx context.Context, h formats.Host, repo formats.RepoRef, it formats.ItemRef, _ formats.ServeMode) error {
	if repo.Class != formats.Local {
		return nil
	}
	st, err := hostPort(h)
	if err != nil {
		return err
	}
	pending, err := st.Pending(ctx, it.ID)
	if err == nil && pending {
		return notFound("complete revision with the file " + it.Path)
	}
	return err
}
