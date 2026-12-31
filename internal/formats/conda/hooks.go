package conda

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// shardKeep is how long a replaced shard stays served by its hash (R-CONDA-010, CEP-16, Q-CONDA-36): a client that read the index before
// the commit may still ask for it.
const shardKeep = 7 * 24 * time.Hour

// shardsSince is the time from which on a replaced shard is still served.
func (f *Format) shardsSince() time.Time { return f.now().Add(-shardKeep) }

// OnCommit runs in the transaction that wrote a package file (R-CONDA-008). It takes the package row lock of the name, then the
// repository's index revision (R-CONDA-010), so that the checks after them run alone among the commits that could break them: the path
// once (Q-CONDA-6) and the name's first version (another publish may have taken it meanwhile). It creates the version, or joins it when
// the version holds a file of another subdir or build (Q-CONDA-33), sets the file's properties, records the file's record and its link
// scripts (R-CONDA-11570), writes the
// name's shard again, removes the repository's shards replaced more than seven days ago (Q-CONDA-36) and records package.published.
// A remote's fill is commitFill's (remote_fill.go), a copy OnItemsCopied's (copy.go), which is no commit. Anything else is refused: a file
// enters a local Conda repository through its upload, the deploy through /files/ included, or a copy; a file that reached it any other way
// would be one no index lists.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if c.Origin == formats.OriginFill {
		return f.commitFill(ctx, tx, c)
	}
	if p, ok := c.Payload.(*upload); ok {
		return f.commitFile(ctx, tx, c, p)
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"A package file reaches a Conda repository through its upload (PUT of <subdir>/<file>) or a deploy through /files/; "+
			"a write of another kind is not accepted.")
}

func (f *Format) commitFile(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *upload) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	name, v := p.record.Index.Name, p.record.Index.Version
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
	if err != nil {
		return err
	}
	rev, err := st.RaiseRevision(ctx, tx, c.Repo.ID)
	if err != nil {
		return err
	}
	var sum [32]byte
	copy(sum[:], c.Digests.SHA256)
	repeat, err := admit(ctx, st, tx, c.Repo.ID, p.cp, sum)
	switch {
	case err != nil:
		return err
	case repeat:
		// The same bytes stored meanwhile: the publish finds the repeat when it asks again (publish).
		return fileExists(p.cp.path())
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first, ownFirst := len(live) == 0, formats.OwnVersions(live) == 0
	if ownFirst && p.shadowSkipped {
		// The last own version went away between the shadowing check and this commit: R-REPO-048 has not been asked.
		return retryLater(name)
	}
	target := formats.Target{Package: name, Version: v, Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	claim := ""
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, name)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	vid, err := joinVersion(ctx, c, pkg, live, v)
	if err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, p.record.Properties()); err != nil {
		return err
	}
	if err := st.PutRecord(ctx, tx, recordRow(c, p.cp, p.record, p.about)); err != nil {
		return err
	}
	if err := p.scripts.set(ctx, tx, st, c.Packages, c.Item, c.Repo.ID, name); err != nil {
		return err
	}
	if err := declareVersion(ctx, tx, st, c.Packages, vid, c.Repo.ID, name, v); err != nil {
		return err
	}
	if err := writeShard(ctx, tx, st, c.Repo.ID, p.cp.subdir, name, rev.ChangedAt, &f.bounds.Shard); err != nil {
		return err
	}
	if _, err := st.PruneShards(ctx, tx, c.Repo.ID, rev.ChangedAt.Add(-shardKeep)); err != nil {
		return err
	}
	pub := rows.Published{RepoKey: p.repoKey, Name: name, Version: v, Path: c.Path.Path, SHA256: sum, Size: c.Size, Actor: c.Actor}
	if ownFirst {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, p.shadowing.undetermined, p.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}

// joinVersion links the file to its version (Q-CONDA-33): a name and version are one version of the package however many subdirs and
// builds hold a file of it; the first file creates the version and leads it. It returns the version.
func joinVersion(ctx context.Context, c formats.CommitEvent, pkg formats.PackageRef, live []formats.VersionRow, v string) (formats.VersionID, error) {
	return linkVersion(ctx, c.Packages, pkg, live, v, c.Item, c.Actor)
}

// linkVersion links item to the live version v, or creates v with it as its lead, and returns the version.
func linkVersion(ctx context.Context, w formats.PackageWriter, pkg formats.PackageRef, live []formats.VersionRow, v string, item formats.ItemRef, actor string) (formats.VersionID, error) {
	if i := slices.IndexFunc(live, func(r formats.VersionRow) bool { return r.Version == v }); i >= 0 {
		return live[i].ID, w.LinkItem(ctx, item, live[i].ID, false)
	}
	return w.InsertVersion(ctx, pkg, formats.NewVersion{Version: v, DisplayVersion: v, LeadItem: &item, CreatedBy: actor})
}

// declareVersion writes what a version declares, read from its live files in the transaction that stored, removed or restored one of them
// (R-CONDA-023): its attributes, which the screens and the search read (R-CONDA-022, view.go), as the facts of the file stored last that
// has any (Q-CONDA-52490), none when no live file has one; and the rows of its dependencies and its runtime (Store.PutVersionFacts).
func declareVersion(ctx context.Context, tx formats.Tx, st Store, w formats.PackageWriter, vid formats.VersionID, repoID int64, name, v string) error {
	facts, err := st.VersionFacts(ctx, tx, repoID, name, v)
	if err != nil {
		return err
	}
	if err := w.SetVersionAttributes(ctx, vid, facts); err != nil {
		return err
	}
	return st.PutVersionFacts(ctx, tx, int64(vid), repoID, name, v)
}

// shardCharge is what a commit holds while it writes the shard of a name of files records, bytes together: the records as they are read
// and in the shard's form, the shard, and its compressor.
func shardCharge(files, bytes int64) int64 {
	return 3*bytes + 512*files + repodata.CompressorBytes(bytes)
}

// writeShard writes the shard of a name in a subdir again from its live records in tx (R-CONDA-010), as of the revision's time at: the
// shard it replaces stays served by its hash for seven days; a name without a live file in the subdir has no current shard. An upload
// holds it to within ([makeShard]); nil refuses nothing: a removal and a reindex write what is there, and a copy and a restore asked
// fitsShard.
func writeShard(ctx context.Context, tx formats.Tx, st Store, repoID int64, subdir, name string, at time.Time, within *untrusted.Limits) error {
	s, err := makeShard(ctx, tx, st, repoID, subdir, name, within)
	if err != nil {
		return err
	}
	if s.Body == nil {
		return st.DropShard(ctx, tx, repoID, subdir, name, at)
	}
	return st.PutShard(ctx, tx, s, at)
}

// makeShard makes the shard of a name in a subdir from its live records, without a body for a name that has none. A shard past what
// Quader reads of one, within, is refused with 409 conda_name_full (Q-CONDA-1591); nil refuses nothing.
func makeShard(ctx context.Context, tx formats.Tx, st Store, repoID int64, subdir, name string, within *untrusted.Limits) (rows.Shard, error) {
	out := rows.Shard{RepoID: repoID, Subdir: subdir, Name: name}
	recs, err := st.NameRecords(ctx, tx, repoID, subdir, name)
	if err != nil || len(recs) == 0 {
		return out, err
	}
	s, err := shardOf(recs)
	if err != nil {
		return out, err
	}
	if within == nil {
		out.Body, out.SHA256, err = repodata.WriteShard(s)
	} else {
		out.Body, out.SHA256, err = repodata.WriteShardWithin(s, *within)
	}
	if full := (*repodata.ShardFull)(nil); errors.As(err, &full) {
		return out, nameFull(name, subdir, full)
	}
	return out, err
}

// shardOf is a name's shard from its records (R-CONDA-006): a .tar.bz2 file's record in packages, a .conda file's in packages.conda.
func shardOf(recs []rows.Record) (repodata.Shard, error) {
	var s repodata.Shard
	for _, r := range recs {
		rec, err := condapkg.ParseRecord(r.JSON)
		if err != nil {
			return repodata.Shard{}, err
		}
		raw, err := repodata.EncodeRecord(rec)
		if err != nil {
			return repodata.Shard{}, err
		}
		fn, err := condapkg.ParseFileName(r.File)
		if err != nil {
			return repodata.Shard{}, err
		}
		sr := repodata.ShardRecord{File: r.File, Raw: raw}
		if fn.Type == condapkg.TarBz2 {
			s.Packages = append(s.Packages, sr)
		} else {
			s.Conda = append(s.Conda, sr)
		}
	}
	return s, nil
}
