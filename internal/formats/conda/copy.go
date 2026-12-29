package conda

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

var _ formats.ItemsCopier = (*Format)(nil)

// OnItemsCopied implements [formats.ItemsCopier] (R-CONDA-001, storage.md R-STOR-019): a version copied into a local Conda repository is
// stored there as uploads of the same files store it, in the copy's transaction. A version is its files of every subdir and build
// (Q-CONDA-33), each at its path, which every channel shares; the platform has linked each to the source's blob and carried its conda.*
// properties, conda.unverified among them. The copier reads no byte of a file and decides what an upload decides (hooks.go, upload.go):
//
//	the name's package row lock, then the repository's index revision, as every commit
//	each file once at its path (Q-CONDA-6): the same bytes are the same copy again, other bytes and a file in the trash refuse the unit
//	the ownership and, for the name's first version, the auto claim, as the caller of the copy (storage.md Q-STOR-762)
//	each file's record as the source's live row describes it, facts included; a file without one refuses the unit, and so does one whose
//	record an upload is refused for (checkCopied), which a remote stores
//	what the version declares, from the target's own rows (declareVersion), so that it tells nothing of a file that was not copied
//	each subdir's shard of the name once, held to the bound of one (Q-CONDA-1591) and charged to the replica's memory (chargeCopy)
//	package.published per file, with the source repository
//
// A copy leaves the source as it is; a move's removal is OnItemsRemoved's (delete.go).
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	files, err := copiedFiles(e)
	if err != nil {
		return err
	}
	name := e.TargetPackage
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, name, name)
	if err != nil {
		return err
	}
	if files, err = notHeld(ctx, st, tx, e.Target.ID, files); err != nil || len(files) == 0 {
		return err
	}
	rev, err := st.RaiseRevision(ctx, tx, e.Target.ID)
	if err != nil {
		return err
	}
	claim, vid, err := linkCopied(ctx, e, pkg, files)
	if err != nil {
		return err
	}
	if err := copyRecords(ctx, tx, st, e, files); err != nil {
		return err
	}
	if err := declareVersion(ctx, tx, st, e.Packages, vid, e.Target.ID, name, e.TargetVersion); err != nil {
		return err
	}
	if err := f.copyShards(ctx, tx, st, e.Target.ID, name, files, rev.ChangedAt); err != nil {
		return err
	}
	if _, err := st.PruneShards(ctx, tx, e.Target.ID, rev.ChangedAt.Add(-shardKeep)); err != nil {
		return err
	}
	for _, c := range files {
		pub := rows.Published{
			RepoKey: e.Target.Name.String(), Name: name, Version: e.TargetVersion, Path: c.cp.path(), SHA256: c.sum, Size: c.it.Size, Actor: e.Actor,
			Claim: claim, CopiedFrom: e.Source.Name.String(),
		}
		claim = "" // the name's, told once
		if err := st.RecordPublished(ctx, tx, pub); err != nil {
			return err
		}
	}
	return nil
}

// copiedFile is a package file of a copied unit.
type copiedFile struct {
	it  formats.CopiedItem
	cp  condaPath
	sum [32]byte
}

// copiedFiles reads the unit's paths, the copy of the source version's lead first: a unit is the package files of one version, each at a
// path that names the version.
func copiedFiles(e formats.CopyEvent) ([]copiedFile, error) {
	var out []copiedFile
	for _, it := range e.Items {
		cp, ok := parsePath(it.Target.Path)
		if !ok || cp.kind != kindFile || cp.file.Name != e.TargetPackage || cp.file.Version != e.TargetVersion {
			return nil, errs.E(errs.Conflict, errs.CodeConflict,
				"A Conda repository takes a copy of a version of a package with its files, each at <subdir>/<name>-<version>-<build>.conda or "+
					".tar.bz2; "+it.Target.Path+" is none of them.")
		}
		c := copiedFile{it: it, cp: cp}
		copy(c.sum[:], it.SHA256)
		out = append(out, c)
	}
	lead := func(c copiedFile) int {
		if c.it.Source.ID == e.SourceVersion.LeadItem {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(out, func(a, b copiedFile) int { return cmp.Compare(lead(a), lead(b)) })
	return out, nil
}

// notHeld holds each file to the target as an upload of it (admit) and leaves out those the target has with the same bytes.
func notHeld(ctx context.Context, st Store, tx formats.Tx, repoID int64, files []copiedFile) ([]copiedFile, error) {
	var out []copiedFile
	for _, c := range files {
		repeat, err := admit(ctx, st, tx, repoID, c.cp, c.sum)
		if err != nil {
			return nil, err
		}
		if !repeat {
			out = append(out, c)
		}
	}
	return out, nil
}

// linkCopied claims the name as an upload does and links the files to the target's version, which the first of them creates and leads when
// the target has none. It returns the auto claim's outcome, "" when none was asked, and the version. Whether a name the target holds only
// as copies of an upstream's versions is claimed is the host's to ask (formats.PackageWriter.AutoClaim).
func linkCopied(ctx context.Context, e formats.CopyEvent, pkg formats.PackageRef, files []copiedFile) (claim string, vid formats.VersionID, err error) {
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return "", 0, err
	}
	first := len(live) == 0
	target := formats.Target{
		Package: e.TargetPackage, Version: e.TargetVersion, Path: files[0].cp.path(), Actions: []formats.Action{formats.ActionDeploy},
	}
	if err := e.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return "", 0, err
	}
	if first {
		res, err := e.Packages.AutoClaim(ctx, e.TargetPackage)
		if err != nil {
			return "", 0, err
		}
		claim = res.String()
	}
	vid, err = linkVersion(ctx, e.Packages, pkg, live, e.TargetVersion, files[0].it.Target, e.Actor)
	for _, c := range files[1:] {
		if err != nil {
			break
		}
		err = e.Packages.LinkItem(ctx, c.it.Target, vid, false)
	}
	return claim, vid, err
}

// copyRecords writes the files' records from the source's live ones. A file the source keeps none of, or one of other bytes, refuses the
// unit: what an index would list of it is not known.
func copyRecords(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, files []copiedFile) error {
	recs := make([]rows.Copied, len(files))
	for i, c := range files {
		recs[i] = rows.Copied{Source: c.it.Source.ID, Target: c.it.Target.ID, Subdir: c.cp.subdir, File: c.cp.file.String(), SHA256: c.sum}
	}
	missing, err := st.CopyRecords(ctx, tx, e.Source.ID, e.Target.ID, recs)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return errs.E(errs.Conflict, errs.CodeConflict, missing[0].Subdir+"/"+missing[0].File+
			" is not described as a package file in the source; "+e.Package+" "+e.Version+" is not copied.")
	}
	return checkCopied(ctx, tx, st, e.Target.ID, files)
}

// checkCopied holds each record the copy wrote to what an upload's is held to (readUpload, R-CONDA-005, Q-CONDA-60790): the first that
// fails refuses the unit with the sentence an upload of its file is refused with (storage.md Q-STOR-741). The record holds all the check
// reads, so no file is read; one record is held at a time.
func checkCopied(ctx context.Context, tx formats.Tx, st Store, repoID int64, files []copiedFile) error {
	for _, c := range files {
		r, found, err := st.Record(ctx, tx, repoID, c.cp.subdir, c.cp.file.String())
		if err != nil {
			return err
		}
		if !found {
			return errs.E(errs.Internal, errs.CodeInternal, "conda: the copied record of "+c.cp.path()+" is not in its repository")
		}
		rec, err := condapkg.ParseRecord(r.JSON)
		if err == nil {
			err = rec.Index.CheckContents()
		}
		if e, ok := errs.As(err); ok {
			return untrusted.UploadRefusedBecause(c.cp.path(), e.Detail)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// copyShards writes the name's shard of every subdir the copy stored a file in, one after the other, each once however many files it
// brought.
func (f *Format) copyShards(ctx context.Context, tx formats.Tx, st Store, repoID int64, name string, files []copiedFile, at time.Time) error {
	subdirs := map[string]bool{}
	for _, c := range files {
		subdirs[c.cp.subdir] = true
	}
	for _, s := range sortedNames(subdirs) {
		release, err := chargeCopy(ctx, tx, st, repoID, s, name)
		if err != nil {
			return err
		}
		err = writeShard(ctx, tx, st, repoID, s, name, at, &f.bounds.Shard)
		release()
		if err != nil {
			return err
		}
	}
	return nil
}

// chargeCopy charges what the shard of a name holds to the replica's memory guard, as an upload's commit does before its transaction
// (Q-CONDA-20050). A copy knows the size only in its transaction, which must not wait for memory while it holds a connection and the
// repository's lock: a replica without room now refuses the copy with 503 server_busy, and nothing is stored.
func chargeCopy(ctx context.Context, tx formats.Tx, st Store, repoID int64, subdir, name string) (release func(), err error) {
	files, size, err := st.NameSize(ctx, tx, repoID, subdir, name)
	if err != nil {
		return nil, err
	}
	release, ok := workmem.ChargeNow(ctx, shardCharge(files, size))
	if !ok {
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy,
			"The replica's memory has no room for the index of "+name+" now; nothing was copied. Try again.", errs.WithRetryAfter(time.Second))
	}
	return release, nil
}
