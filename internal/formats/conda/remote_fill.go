package conda

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// What a remote checks of what it fetched before it stores it (R-CONDA-012, R-CONDA-014): the engine has held a shard to its hash and a
// listed file to its record's sha256 (BeforeArtifact) before the hook runs; the hook holds a shard to the name the index gives it, and
// reads a package file as an upload's is read.
//
//	shard ─▶ every record's name is the shard's (Q-CONDA-42), else 502 upstream_package_mismatch, nothing stored
//	         it names no place of its own for its files (Q-CONDA-80), else 502 upstream_error, nothing stored
//	file  ─▶ condapkg.Read: the file its path names, in its subdir (R-CONDA-004), else 502 upstream_package_mismatch
//	         the record's size, where it names one, else 502 upstream_integrity_mismatch
//	         OnCommit: the version, the properties, the record from the bytes (commitFill), conda.unverified on a file no record names

// UnverifiedProperty marks a remote's package file that no record of its upstream's indexes named, so that nothing held it to a digest
// before it was stored (Q-CONDA-10, Q-CONDA-41, H-4042).
const UnverifiedProperty = "conda.unverified"

// filled travels from InspectFill to OnCommit: the record read from the stored bytes and whether a record of the upstream named it.
type filled struct {
	cp condaPath
	reading
	unverified bool
}

// InspectsFill implements [formats.FillInspector]: every shard and package file a remote fetches.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	cp, ok := parsePath(p.Path)
	return ok && (cp.kind == kindShard || cp.kind == kindFile)
}

// StreamsFill implements [formats.FillStreamer]: a package file may be large and streams to the client that leads its fetch while it
// arrives; a refusal of the hook aborts that answer. A shard is small and held back until it passed.
func (remoteAdapter) StreamsFill(p formats.Path) bool {
	cp, ok := parsePath(p.Path)
	return ok && cp.kind == kindFile
}

// InspectFill implements [formats.FillInspector] (R-CONDA-012, R-CONDA-014, Q-CONDA-42).
func (a remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	cp, ok := parsePath(p.Path)
	switch {
	case !ok:
		return nil, nil
	case cp.kind == kindShard:
		f, _ := a.pendingOf(rc, p)
		return nil, checkShard(ctx, p.Path, f, sp)
	case cp.kind == kindFile:
		f, known := a.pendingOf(rc, p)
		return a.f.inspectFile(ctx, cp, f, known, sp)
	}
	return nil, nil
}

// checkShard holds a fetched shard to the one name the stored index gives its hash (Q-CONDA-42): every record's name member, and the name
// of its file name where Quader reads it, is that name. A client takes a record's name from the record, so a shard that listed builds of
// another name would add them to that name from a channel a virtual repository does not take it from. A shard fetched without what the
// index said of it is refused: nothing could hold it to a name.
func checkShard(ctx context.Context, path string, f fetch, sp formats.Spooled) error {
	if len(f.owners) != 1 {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch,
			"The shard "+pathBase(path)+" is named by "+strconv.Itoa(len(f.owners))+" package names of the upstream's shard index, not one; it is not stored.")
	}
	rc, err := sp.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	body, err := readBounded(rc, maxShardBytes, "shard")
	if err != nil {
		return err
	}
	_, err = holdShard(ctx, body, f.owners[0])
	return err
}

// holdShard reads a shard the index gives to owner, holds every record to that name (Q-CONDA-42) and refuses a shard that names a place of
// its own for its files (Q-CONDA-80): its name is the hash of its bytes, so nothing can be taken out of it.
func holdShard(ctx context.Context, body []byte, owner string) (repodata.Shard, error) {
	s, err := repodata.ReadShard(ctx, body, shardLimits())
	if err != nil {
		return repodata.Shard{}, invalidUpstream("shard of "+owner, err)
	}
	for _, sec := range [][]repodata.ShardRecord{s.Packages, s.Conda} {
		for _, r := range sec {
			facts, err := r.Facts()
			if err != nil {
				return repodata.Shard{}, invalidUpstream("shard of "+owner, err)
			}
			if other := recordName(r.File, facts); other != owner {
				return repodata.Shard{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "The upstream's shard of "+owner+
					" lists "+strconv.Quote(truncate(r.File, 220))+" as a record of "+strconv.Quote(truncate(other, 70))+"; a shard lists "+
					"its own name's records only, and this one is not stored (formats/conda.md Q-CONDA-42).")
			}
		}
	}
	if err := checked(ctx, "shard of "+owner, s.Address()); err != nil {
		return repodata.Shard{}, err
	}
	return s, nil
}

// recordName is the package a shard's record is of: its name member, unless its file name, where Quader reads one, names another.
func recordName(file string, facts repodata.RecordFacts) string {
	if fn, err := condapkg.ParseFileName(file); err == nil && fn.Name != facts.Name {
		return fn.Name
	}
	return facts.Name
}

// inspectFile reads a fetched package file as an upload's is read (R-CONDA-004): the file its path names, in its subdir, within the
// format's bounds, and its record made from the stored bytes; the record the upstream's index lists for it binds its size (its sha256 the
// engine checked). A file Quader does not read is 502 and is not stored.
func (f *Format) inspectFile(ctx context.Context, cp condaPath, fx fetch, known bool, sp formats.Spooled) (*formats.Inspection, error) {
	if known && fx.record.listed && fx.record.size >= 0 && fx.record.size != sp.Size() {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The upstream sent "+strconv.FormatInt(sp.Size(), 10)+
			" bytes of "+cp.file.String()+", whose record names "+strconv.FormatInt(fx.record.size, 10)+"; it is not stored.")
	}
	rd, err := f.read(ctx, sp, cp)
	if err != nil {
		if e, ok := errs.As(err); ok && (e.Kind == errs.Invalid || e.Kind == errs.TooLarge || e.Code == untrusted.CodeRefused) {
			if errors.Is(err, condapkg.ErrAnotherPath) {
				err = errors.New(e.Detail) // another package, which no reader refused (errs.RefusalOf)
			}
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "The upstream's "+cp.file.String()+
				" is not the conda package its path names: "+strings.TrimSuffix(e.Detail, ".")+". It is not stored.", errs.WithCause(err))
		}
		return nil, err
	}
	rec, ix := rd.record, rd.record.Index
	return &formats.Inspection{
		Package: ix.Name, Version: ix.Version, Properties: fillProperties(rec, !known || !fx.record.listed),
		Payload: &filled{cp: cp, reading: rd, unverified: !known || !fx.record.listed},
	}, nil
}

// fillProperties are a fetched file's properties: its record's, and the mark of a file no record named.
func fillProperties(rec condapkg.Record, unverified bool) map[string]string {
	props := rec.Properties()
	if unverified {
		props[UnverifiedProperty] = "true"
	}
	return props
}

// commitFill records a package file a remote stored (R-CONDA-014), so that the screens, the cleanup and the catalogue see a remote's
// versions as a local's: the name's package row lock first, the version created or joined (Q-CONDA-33), the file's properties, its
// record from the stored bytes, its link scripts (R-CONDA-11570) and what its version declares (declareVersion). A remote claims nothing, publishes nothing and writes no
// shard: its indexes are its upstream's. A shard becomes an item and nothing else.
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	cp, ok := parsePath(c.Path.Path)
	switch {
	case ok && cp.kind == kindShard:
		return nil
	case !ok || cp.kind != kindFile:
		return errs.E(errs.Conflict, errs.CodeConflict, "A Conda remote stores shards and package files only.")
	}
	var fp *filled
	if c.Inspection != nil {
		fp, _ = c.Inspection.Payload.(*filled)
	}
	if fp == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "conda: a remote's package file reached its commit unread")
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	name, v := fp.record.Index.Name, fp.record.Index.Version
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	vid, err := joinVersion(ctx, c, pkg, live, v)
	if err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, fillProperties(fp.record, fp.unverified)); err != nil {
		return err
	}
	if err := st.PutRecord(ctx, tx, recordRow(c, fp.cp, fp.record, fp.about)); err != nil {
		return err
	}
	if err := fp.scripts.set(ctx, tx, st, c.Packages, c.Item, c.Repo.ID, name); err != nil {
		return err
	}
	return declareVersion(ctx, tx, st, c.Packages, vid, c.Repo.ID, name, v)
}

// recordRow is the data port's row of the file a commit stored: its record and the facts it gives its version.
func recordRow(c formats.CommitEvent, cp condaPath, rec condapkg.Record, about condapkg.About) rows.Record {
	ix := rec.Index
	return rows.Record{
		ItemID: c.Item.ID, RepoID: c.Repo.ID, Subdir: cp.subdir, File: cp.file.String(), Name: ix.Name, Version: ix.Version,
		Build: ix.Build, BuildNumber: ix.BuildNumber, SHA256: rec.SHA256, JSON: rec.JSON(),
		Facts: attributesOf(rec, about), State: rows.StateLive,
	}
}
