package npm

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/manifest"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/formats/npm/tarball"
)

// publishCommit travels from the publish handler through the item store to
// OnCommit as the commit's payload, and carries the result back: the handler reads
// the revision and the tags after the commit.
type publishCommit struct {
	name    name.Name
	version string
	tag     string
	// stored is the manifest to store (R-NPM-007), res the validated tarball and
	// installScript the rule of R-NPM-007 applied to it.
	stored        manifest.Manifest
	res           *tarball.Result
	installScript bool
	// principal is the id of the publishing principal, "" for none.
	principal string
	audit     rows.Audit
	// shadowing is what the shadowing check found of a first version (R-REPO-048).
	shadowing rows.Shadowing
	// shadowSkipped says that the shadowing check asked nothing because the repository held a
	// live version when it ran.
	shadowSkipped bool
	// latestGuard is npm.latestGuard of the repository the publish goes to.
	latestGuard bool
	// readable takes the publisher's view of the package's versions, in the commit's transaction
	// and on the index the commit-time decision moved the request to, and answers whether the
	// publisher may read a version; nil reads every version. A tag at a version the publisher may
	// not read is not moved (Q-NPM-85).
	readable func(context.Context) (func(version string) bool, error)

	// Filled by the hook: latest is the tag after the commit, kept says that the latest guard
	// held it, held that the tag of the publish stayed at a version the publisher may not read.
	pkg    formats.PackageID
	rev    formats.RevSeq
	latest string
	kept   bool
	held   bool
}

// sigstoreCommit is the payload of the provenance bundle, the companion of the
// tarball's commit: its hook links the item to the version the tarball's hook created
// in the same transaction.
type sigstoreCommit struct {
	name    name.Name
	version string

	rev formats.RevSeq
}

// OnCommit runs in the transaction that wrote an item (R-NPM-007 step 5).
//
// A tarball committed by a publish creates the package rows, claims the name,
// stores the version with its tags and writes the audit event; a provenance bundle
// is linked to its version. Anything else is refused: an npm repository holds
// versions that a publish created, on their canonical paths, and a raw upload would
// put a file there that no document lists and that R-NPM-008 could not protect
// (raw deploy of a tarball without the client is R-NPM-036, P1). A fill (remote
// repositories) is not served yet.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	switch p := c.Payload.(type) {
	case *publishCommit:
		return f.commitVersion(ctx, tx, c, p)
	case *sigstoreCommit:
		return f.commitSigstore(ctx, c, p)
	}
	if c.Origin == formats.OriginFill {
		return f.commitFill(ctx, tx, c)
	}
	return manifest.BadPublish("A file reaches an npm repository through npm publish; a raw upload is not supported.")
}

// commitFill records the tarball a remote repository cached as a version of its package: the package and version rows, with the
// item linked as the version's lead item, so that the scanning evaluates the version in the fill's commit and a block reaches
// the item (R-VULN-001, R-VULN-011, R-VULN-015, Q-VULN-35). A remote version row is told from a published one by the class of
// its repository. Its row of npm_versions, which the package screens read, is written by the job the commit queues, from the
// version's entry in the stored document and one read of the cached tarball (R-NPM-050): the commit reads no blob. A cached
// version has no npm_packages row and no dist-tags of its own (the remote's documents come from the npm_remote tables). Any
// other file of a fill (a metadata document, a provenance bundle) gets no version. A tarball whose path names no canonical
// package and version gets none.
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if c.Repo.Class != formats.Remote || !strings.HasSuffix(c.Path.Path, tarballSuffix) {
		return nil
	}
	info := f.Classify(c.Path)
	if info.Kind != formats.Content || info.Package == "" || info.Version == "" {
		return nil
	}
	st, err := storeOf(c.Data)
	if err != nil {
		// A host without the bound data port (the conformance kit's) lists the version and queues nothing.
		return linkCached(ctx, c, info.Package, info.Version)
	}
	// The version's attestations are fetched in the background when its entry names dist.attestations (signatures.md R-SIG-026); the
	// job reads the stored document, so a version without them costs no upstream request. A tarball stored again after an eviction is
	// fetched again: the attestations may have gone with it, and the gate must not read the earlier fetch (R-SIG-026).
	var subject [32]byte
	copy(subject[:], c.Digests.SHA256)
	if err := st.EnqueueSignatureFetchAgain(ctx, tx, c.Repo.ID, info.Package+"@"+info.Version, subject); err != nil {
		return err
	}
	if err := linkCached(ctx, c, info.Package, info.Version); err != nil {
		return err
	}
	return st.QueueDescribe(ctx, tx, c.Repo.ID, info.Package, false)
}

// linkCached links the cached tarball to its version as the lead item, creating the version when the repository has none of the number.
func linkCached(ctx context.Context, c formats.CommitEvent, name, version string) error {
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.Version == version {
			return c.Packages.LinkItem(ctx, c.Item, v.ID, true)
		}
	}
	if _, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: version, DisplayVersion: version, LeadItem: &c.Item}); err != nil {
		return err
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
}

func storeOf(data any) (Store, error) {
	st, ok := data.(Store)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The npm data port is not bound.")
	}
	return st, nil
}

func (f *Format) commitVersion(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *publishCommit) error {
	st, err := storeOf(c.Data)
	if err != nil {
		return err
	}
	pkgName := p.name.String()
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, pkgName, pkgName)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.Version == p.version {
			// The commit wrote the item of a version that is stored: only a path that
			// was free can reach here, so another publish took the number meanwhile.
			return errs.E(errs.Conflict, errs.CodeNPMVersionExists, pkgName+"@"+p.version+" is published already; a version is never accepted again with other bytes.")
		}
	}
	first := len(live) == 0
	if first && p.shadowSkipped {
		// The last version went away (an unpublish) between the shadowing check and this commit:
		// the publish gives the repository its first version of the name, and R-REPO-048 has not
		// been asked. The client retries, and the check then runs.
		return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			pkgName+" lost its last version while this publish ran; try again.", errs.WithRetryAfter(time.Second))
	}
	if err := f.claim(ctx, c.Packages, opPublish, pkgName, p.version, first); err != nil {
		return err
	}
	claim := ""
	if first {
		res, err := c.Packages.AutoClaim(ctx, pkgName)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	vid, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: p.version, DisplayVersion: p.version, LeadItem: &c.Item, CreatedBy: c.Actor,
	})
	if err != nil {
		return err
	}
	rev, at, err := c.Packages.BumpRevision(ctx, pkg)
	if err != nil {
		return err
	}
	props := map[string]string{"npm.name": pkgName, "npm.version": p.version}
	if p.name.IsScoped() {
		props["npm.scope"] = "@" + p.name.Scope()
	}
	if err := c.Packages.SetProperties(ctx, c.Item, props); err != nil {
		return err
	}
	stored, err := json.Marshal(p.stored)
	if err != nil {
		return err
	}
	cur, err := st.Tags(ctx, tx, int64(pkg.ID))
	if err != nil {
		return err
	}
	var readable func(string) bool
	if p.readable != nil {
		if readable, err = p.readable(ctx); err != nil {
			return err
		}
	}
	tags, out := tagAfterPublish(cur, p.tag, p.version, p.latestGuard, readable)
	kept, held := out == tagGuarded, out == tagHeld
	err = st.Publish(ctx, tx, rows.PublishInput{
		RepoID: c.Repo.ID, PackageID: int64(pkg.ID), VersionID: int64(vid), ItemID: c.Item.ID, Name: pkgName, NameFold: p.name.Fold(), Version: p.version,
		Manifest: stored, Integrity: p.res.Integrity(), Shasum: p.res.SHA1Hex(),
		FileCount: p.res.FileCount, UnpackedSize: p.res.UnpackedSize,
		HasInstallScript: p.installScript, HasShrinkwrap: p.res.HasShrinkwrap,
		Readme: p.res.Readme, ReadmeFilename: p.res.ReadmeFilename,
		Tag: p.tag, Tags: tags, LatestKept: kept, TagHeld: held, At: at, PublishedBy: c.Actor, Claim: claim, Audit: p.audit,
		Shadowing: shadowingOf(first, p.shadowing),
	})
	if err != nil {
		return err
	}
	p.pkg, p.rev, p.latest, p.kept, p.held = pkg.ID, rev, tags["latest"], kept, held
	return nil
}

// shadowingOf is what the commit records of the shadowing check: only the publish that
// gives the repository its first version of a name is a shadowing one.
func shadowingOf(first bool, s rows.Shadowing) rows.Shadowing {
	if !first {
		return rows.Shadowing{}
	}
	return s
}

// commitSigstore links the provenance bundle to the version of the tarball. The
// bundle is a companion of the tarball's commit, so its hook runs after the tarball's
// in the same transaction and the version is live by then; a version that is not is a
// conflict, and rolls the tarball back with it.
func (f *Format) commitSigstore(ctx context.Context, c formats.CommitEvent, p *sigstoreCommit) error {
	pkgName := p.name.String()
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, pkgName, pkgName)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.Version != p.version {
			continue
		}
		if err := f.claim(ctx, c.Packages, opPublish, pkgName, p.version, false); err != nil {
			return err
		}
		if err := c.Packages.LinkItem(ctx, c.Item, v.ID, false); err != nil {
			return err
		}
		rev, _, err := c.Packages.BumpRevision(ctx, pkg)
		if err != nil {
			return err
		}
		p.rev = rev
		return nil
	}
	return errs.E(errs.Conflict, errs.CodeNPMVersionUnpublished, pkgName+"@"+p.version+" is not published any more; its provenance bundle is not stored.")
}

// operation is a write whose ownership and action R-AUTHZ-007 fixes.
type operation int

const (
	opPublish operation = iota + 1
	opDistTag
	opUnpublish
	opDeprecate
)

// claim is the ownership check of a write in its transaction (R-AUTHZ-018, C-14),
// to be called under the package row lock EnsureLocked took. A publish adds a
// version, and the first version of a name claims it; a change of a dist-tag, an
// unpublish and a deprecation are writes by an owner, a holder of manage or
// content:bypass. The work packages that build the other three call it with their
// operation, so every write of npm asks the same question the same way.
func (f *Format) claim(ctx context.Context, w formats.PackageWriter, op operation, pkg, version string, firstVersion bool) error {
	// The ownership of a name is a question about the package as a whole: the path is the package document's, the
	// name itself (PackageDocumentPath, Q-AUTHZ-250).
	t := formats.Target{Package: pkg, Version: version, Path: pkg, Actions: []formats.Action{formats.ActionDeploy}}
	if op == opUnpublish {
		t.Actions = []formats.Action{formats.ActionDelete}
	}
	return w.Claim(ctx, t, formats.OwnershipWrite{Publish: op == opPublish, FirstVersion: firstVersion})
}
