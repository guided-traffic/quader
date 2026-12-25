package gomod

import (
	"context"
	"crypto/sha256"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
)

// upload travels from the publish through the item store to OnCommit as the payload of the zip's commit.
type upload struct {
	in            *incoming
	repoKey       string
	shadowing     shadowing
	shadowSkipped bool
	// versionID is the version the zip's hook created, which the .mod's hook joins.
	versionID formats.VersionID
}

// modCommit is the payload of the .mod, the companion of the zip's commit.
type modCommit struct{ up *upload }

// OnCommit runs in the transaction that wrote an item (R-GO-006, R-GO-007). A remote's fill gives its version the rows (commitFill,
// R-GO-010). The zip of a publish takes the module's package row lock
// and then the lock of its path's case fold, so that the checks after them run alone among the commits that could break them: the
// version once and the path's case (another publish may have taken either meanwhile). It creates the version (claiming the module for
// its first one), sets the zip's properties and records the version's row and package.published. The .mod joins its version. Anything
// else is refused: a module enters a Go repository through its publish, the deploy through /files/ included, or a copy, which writes its
// rows in OnItemsCopied (copy.go, R-GO-009); a file that reached it any other way would be one no list names.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
		return f.commitFill(ctx, tx, c)
	}
	switch p := c.Payload.(type) {
	case *upload:
		return f.commitZip(ctx, tx, c, p)
	case *modCommit:
		if p.up.versionID == 0 {
			return errs.E(errs.Internal, errs.CodeInternal, "go: the .mod of "+p.up.in.module()+" "+p.up.in.version()+" has no version")
		}
		if err := c.Packages.LinkItem(ctx, c.Item, p.up.versionID, false); err != nil {
			return err
		}
		return c.Packages.SetProperties(ctx, c.Item, map[string]string{"go.module": p.up.in.module(), "go.version": p.up.in.version()})
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"A module reaches a Go repository through its publish (PUT of the zip), a deploy through /files/ or a copy of its version; a "+
			"write of another kind is not accepted.")
}

func (f *Format) commitZip(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *upload) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	in := p.in
	// The package row lock first and the lock of the fold after it, in every hook: no two transactions wait on each other in a circle.
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, in.module(), in.module())
	if err != nil {
		return err
	}
	folded := modpath.Fold(in.module())
	if err := st.LockFolded(ctx, tx, c.Repo.ID, folded); err != nil {
		return err
	}
	repeat, err := in.admit(ctx, st, tx, c.Repo.ID)
	switch {
	case err != nil:
		return err
	case repeat:
		// The same files stored meanwhile: the publish finds the repeat when it asks again (publish).
		return versionExists(in.module(), in.version())
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.Version == in.version() {
			return versionExists(in.module(), in.version())
		}
	}
	first, ownFirst := len(live) == 0, formats.OwnVersions(live) == 0
	if ownFirst && p.shadowSkipped {
		// The last own version went away between the shadowing check and this commit: R-REPO-048 has not been asked.
		return retryLater(in.module())
	}
	target := formats.Target{Package: in.module(), Version: in.version(), Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	claim := ""
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, in.module())
		if err != nil {
			return err
		}
		claim = res.String()
	}
	id, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: in.version(), DisplayVersion: in.version(), LeadItem: &c.Item, Attributes: in.facts, CreatedBy: c.Actor,
	})
	if err != nil {
		return err
	}
	p.versionID = id
	// The modules the version requires are who it depends on (R-GO-020, R-API-086).
	if err := st.PutVersionFacts(ctx, tx, int64(id), in.facts); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, properties(in.m)); err != nil {
		return err
	}
	m := in.m
	row := rows.Version{
		RepoID: c.Repo.ID, Module: in.module(), Folded: folded, Version: in.version(), ZipHash: m.ZipHash, ModHash: m.ModHash,
		Facts: in.facts, Readme: rows.Readme{Name: m.README.Name, Text: m.README.Text, Cut: m.README.Cut}, State: rows.StateLive,
	}
	if err := st.PutVersion(ctx, tx, row); err != nil {
		return err
	}
	pub := rows.Published{
		RepoKey: p.repoKey, Module: in.module(), Version: in.version(), Path: c.Path.Path, ModPath: in.modPath(),
		SHA256: sum32(c.Digests.SHA256), Size: c.Size, ModSHA256: sha256.Sum256(m.Mod), ModSize: int64(len(m.Mod)),
		ZipHash: m.ZipHash, ModHash: m.ModHash, LeftOut: m.LeftOut(), Actor: c.Actor,
	}
	if ownFirst {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, p.shadowing.undetermined, p.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}

func sum32(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}
