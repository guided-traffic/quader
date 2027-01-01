package deb

import (
	"context"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// localStore is the group of the data port that the local class writes and reads: uploads, coordinates, removal and the stored files
// (R-DEB-006, R-DEB-008, R-DEB-009, R-DEB-013).
type localStore struct{ *group }

func txQueries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// read runs fn in the transaction when there is one and in a short one of its own otherwise.
func (g *group) read(ctx context.Context, tx meta.Tx, fn func(qs *q.Queries) error) error {
	return g.readTx(ctx, tx, func(_ meta.Tx, qs *q.Queries) error { return fn(qs) })
}

// readTx is read for a fn that needs the transaction as well (a lock of internal/cluster).
func (g *group) readTx(ctx context.Context, tx meta.Tx, fn func(tx meta.Tx, qs *q.Queries) error) error {
	run := func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return fn(tx, qs)
	}
	if tx != nil {
		return run(tx)
	}
	return g.o.DB.InTx(ctx, run)
}

// lockDir takes the lock of a Debian remote's release directory (cluster.LockDebRemoteDirectory): the writers of its release documents,
// their re-verification and the parse or the drop of an index it lists run one after the other.
func lockDir(ctx context.Context, tx meta.Tx, repoID int64, dir string) error {
	return cluster.LockRepositoryName(ctx, tx, cluster.LockDebRemoteDirectory, repoID, dir)
}

func toCoords(in []q.DebCoordinatesOfRow) []rows.Coordinate {
	out := make([]rows.Coordinate, 0, len(in))
	for _, c := range in {
		out = append(out, rows.Coordinate{Suite: c.Suite, Component: c.Component})
	}
	return out
}

func suitesOf(cs []rows.Coordinate) []string {
	var out []string
	for _, c := range cs {
		if !slices.Contains(out, c.Suite) {
			out = append(out, c.Suite)
		}
	}
	slices.Sort(out)
	return out
}

// seqsOf returns the numbers of the suites in their order: those of raised as the raise returned them, the others read. The raise is
// the pre-commit step's, and the rows it raised are held to the commit, so a read would return the same: an upload into suites that
// exist reads nothing while it holds them (Q-DEB-171).
func seqsOf(ctx context.Context, qs *q.Queries, repoID int64, suites []string, raised map[string]rows.SuiteSeq) ([]rows.SuiteSeq, error) {
	var unread []string
	for _, s := range suites {
		if _, ok := raised[s]; !ok {
			unread = append(unread, s)
		}
	}
	read := map[string]rows.SuiteSeq{}
	if len(unread) > 0 {
		list, err := qs.DebSuiteSeqs(ctx, q.DebSuiteSeqsParams{RepoID: repoID, Suites: unread})
		if err != nil {
			return nil, err
		}
		for _, s := range list {
			read[s.Suite] = rows.SuiteSeq{Suite: s.Suite, ChangeSeq: s.ChangeSeq, PublishedSeq: s.BuiltSeq}
		}
	}
	out := make([]rows.SuiteSeq, 0, len(suites))
	for _, s := range suites {
		if seq, ok := raised[s]; ok {
			out = append(out, seq)
		} else if seq, ok := read[s]; ok {
			out = append(out, seq)
		}
	}
	return out, nil
}

// raise raises change_seq of the suites and returns their numbers after the raise; a suite that does not exist is no change.
func raise(ctx context.Context, qs *q.Queries, repoID int64, suites []string) (map[string]rows.SuiteSeq, error) {
	if len(suites) == 0 {
		return nil, nil
	}
	list, err := qs.DebRaiseSuites(ctx, q.DebRaiseSuitesParams{RepoID: repoID, Suites: suites})
	if err != nil {
		return nil, err
	}
	out := make(map[string]rows.SuiteSeq, len(list))
	for _, s := range list {
		out[s.Suite] = rows.SuiteSeq{Suite: s.Suite, ChangeSeq: s.ChangeSeq, PublishedSeq: s.BuiltSeq}
	}
	return out, nil
}

func binaryOf(r q.DebBinaryByItemRow) rows.Binary {
	b := rows.Binary{
		ItemID: r.ItemID, RepoID: r.RepoID, Path: r.Path, Package: r.Package, Version: r.Version, Architecture: r.Architecture,
		Source: r.Source, Control: r.Control, Size: r.Size, Trashed: r.Trashed,
	}
	copy(b.SHA256[:], r.Sha256)
	return b
}

// RecordUpload records a package file in the transaction that writes its item: the row, its coordinates (a suite exists from the first
// coordinate that names it) and the raise of change_seq of every suite that gained the file, so the next build reflects it; the raise
// and the numbers of the result's Suites are the transaction's pre-commit step (Q-DEB-157). The file of an identical upload keeps its
// row and gains the coordinates of the request. A package, version and architecture stored with other bytes meets the unique key,
// which is the refusal 409 deb_version_exists (Q-DEB-4): the handler asks first, this is the race.
func (s localStore) RecordUpload(ctx context.Context, tx meta.Tx, in rows.UploadInput) (*rows.UploadResult, error) {
	res := &rows.UploadResult{}
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	bytes, err := indexBytes(in.Binary)
	if err != nil {
		return nil, err
	}
	n, err := qs.DebInsertBinary(ctx, q.DebInsertBinaryParams{
		ItemID: in.ItemID, RepoID: in.RepoID, Package: in.Package, Version: in.Version, Architecture: in.Architecture, Source: in.Source, Control: in.Control,
		IndexBytes: bytes,
	})
	if err != nil {
		if postgres.IsState(err, "23505") {
			return nil, errs.E(errs.Conflict, errs.CodeDebVersionExists,
				in.Package+" "+in.Version+" "+in.Architecture+" is stored already with other bytes; delete the file first, or upload the changed package under a new version.")
		}
		return nil, err
	}
	res.Created = n == 1
	if !res.Created {
		// The row stays as the first upload wrote it, and its size with it.
		stored, err := qs.DebBinaryRow(ctx, q.DebBinaryRowParams{ItemID: in.ItemID, RepoID: in.RepoID})
		if err != nil {
			return nil, err
		}
		for _, r := range stored {
			bytes = r.IndexBytes
		}
	} else {
		// Who depends on what (R-API-086): the version's relations with this file's.
		if err := putDependencies(ctx, qs, in.ItemID); err != nil {
			return nil, err
		}
		// The data archive is read after the upload, by a job (R-DEB-039): its changelog, copyright and file list.
		if _, err := s.queueContents(ctx, tx, in.RepoID, in.Package, 0); err != nil {
			return nil, err
		}
	}
	touched := map[string]bool{}
	fresh := map[string]bool{}
	for _, c := range in.Coordinates {
		made, err := qs.DebEnsureSuite(ctx, q.DebEnsureSuiteParams{RepoID: in.RepoID, Suite: c.Suite})
		if err != nil {
			return nil, err
		}
		if made == 1 {
			fresh[c.Suite] = true
			s.created(tx, in.RepoID)
		}
		added, err := qs.DebInsertCoordinate(ctx, q.DebInsertCoordinateParams{ItemID: in.ItemID, RepoID: in.RepoID, Suite: c.Suite, Component: c.Component})
		if err != nil {
			return nil, err
		}
		if added == 1 {
			res.Added = append(res.Added, c)
			touched[c.Suite] = !fresh[c.Suite]
		}
	}
	all, err := qs.DebCoordinatesOf(ctx, in.ItemID)
	if err != nil {
		return nil, err
	}
	if err := checkBounds(ctx, qs, in.RepoID, len(all)); err != nil {
		return nil, err
	}
	res.Coordinates = toCoords(all)
	s.count(tx, in.RepoID, in.Architecture, bytes, res.Added, false)
	s.raise(tx, in.RepoID, mapKeys(touched), len(res.Added) > 0, func(ctx context.Context, qs *q.Queries, raised map[string]rows.SuiteSeq) (err error) {
		res.Suites, err = seqsOf(ctx, qs, in.RepoID, suitesOf(res.Coordinates), raised)
		return err
	})
	return res, nil
}

func mapKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k, on := range m {
		if on {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// SetCoordinates replaces the coordinates of a stored file (R-DEB-009) and raises change_seq of every suite that gained or lost it, in
// the transaction's pre-commit step with the numbers of the result's Suites (Q-DEB-157). The caller has authorized both sides and holds the
// package's row (Q-DEB-76730). A file would be left without coordinates only by an empty list, which the caller refuses.
func (s localStore) SetCoordinates(ctx context.Context, tx meta.Tx, in rows.CoordinatesChange) (*rows.CoordinatesChanged, error) {
	out := &rows.CoordinatesChanged{}
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	rowsB, err := qs.DebBinaryByPath(ctx, q.DebBinaryByPathParams{RepoID: in.RepoID, Path: in.Path})
	if err != nil {
		return nil, err
	}
	if len(rowsB) == 0 {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no package file at "+in.Path+".")
	}
	b := rowsB[0]
	out.ItemID, out.Package, out.Version = b.ItemID, b.Package, b.Version
	copy(out.SHA256[:], b.Sha256)
	current, err := qs.DebCoordinatesOf(ctx, b.ItemID)
	if err != nil {
		return nil, err
	}
	f := listedFile{ItemID: b.ItemID, RepoID: in.RepoID, Architecture: b.Architecture, Bytes: b.IndexBytes}
	raised, err := s.changeCoordinates(ctx, tx, qs, f, toCoords(current), in.Coordinates, out)
	if err != nil {
		return nil, err
	}
	if err := checkBounds(ctx, qs, in.RepoID, len(in.Coordinates)); err != nil {
		return nil, err
	}
	s.raise(tx, in.RepoID, raised, len(out.Added)+len(out.Removed) > 0, func(ctx context.Context, qs *q.Queries, raised map[string]rows.SuiteSeq) (err error) {
		out.Suites, err = seqsOf(ctx, qs, in.RepoID, suitesOf(in.Coordinates), raised)
		return err
	})
	return out, nil
}

// listedFile is what of a package file's row its coordinates and the sums of their indexes need.
type listedFile struct {
	ItemID, RepoID int64
	Architecture   string
	Bytes          int64
}

// changeCoordinates writes the rows that turn the coordinates have of a file into want, a suite want names first created, and records
// both sides in out and in the sums of the indexes. It returns the suites to raise: every suite that gained or lost the file, without the
// ones it created, which start at change_seq 1.
func (g *group) changeCoordinates(ctx context.Context, tx meta.Tx, qs *q.Queries, f listedFile, have, want []rows.Coordinate, out *rows.CoordinatesChanged) ([]string, error) {
	touched := map[string]bool{}
	fresh := map[string]bool{}
	for _, c := range have {
		if !slices.Contains(want, c) {
			n, err := qs.DebDeleteCoordinate(ctx, q.DebDeleteCoordinateParams{ItemID: f.ItemID, Suite: c.Suite, Component: c.Component})
			if err != nil {
				return nil, err
			}
			if n == 1 {
				g.count(tx, f.RepoID, f.Architecture, f.Bytes, []rows.Coordinate{c}, true)
			}
			out.Removed = append(out.Removed, c)
			touched[c.Suite] = true
		}
	}
	for _, c := range want {
		if slices.Contains(have, c) {
			continue
		}
		made, err := qs.DebEnsureSuite(ctx, q.DebEnsureSuiteParams{RepoID: f.RepoID, Suite: c.Suite})
		if err != nil {
			return nil, err
		}
		if made == 1 {
			fresh[c.Suite] = true
			g.created(tx, f.RepoID)
		}
		n, err := qs.DebInsertCoordinate(ctx, q.DebInsertCoordinateParams{ItemID: f.ItemID, RepoID: f.RepoID, Suite: c.Suite, Component: c.Component})
		if err != nil {
			return nil, err
		}
		if n == 1 {
			g.count(tx, f.RepoID, f.Architecture, f.Bytes, []rows.Coordinate{c}, false)
		}
		out.Added = append(out.Added, c)
		touched[c.Suite] = !fresh[c.Suite]
	}
	return mapKeys(touched), nil
}

// The bounds of R-DEB-009: 32 coordinates per file and 64 suites per repository are read after the rows are written, in the transaction,
// so a crossing rolls the change back; a write that created a suite counts the suites again before its commit (holdSuiteCount). The
// components and the architectures of a suite and the size of its indexes are held in the pre-commit step (applySums).
const (
	maxFileCoordinates = 32
	maxRepoSuites      = 64
	maxSuiteComponents = 32
)

func outOfRange(pointer string, most int64, detail string) error {
	return errs.E(errs.Invalid, errs.CodeValidation, detail, errs.WithFields(errs.AtMost(pointer, most, errs.UnitEntries).Saying(detail)))
}

func checkBounds(ctx context.Context, qs *q.Queries, repoID int64, fileCoordinates int) error {
	if fileCoordinates > maxFileCoordinates {
		return outOfRange("/coordinates", maxFileCoordinates, "A file has at most 32 coordinates.")
	}
	return checkSuiteCount(ctx, qs, repoID)
}

func checkSuiteCount(ctx context.Context, qs *q.Queries, repoID int64) error {
	n, err := qs.DebSuiteCount(ctx, repoID)
	if err != nil {
		return err
	}
	if n > maxRepoSuites {
		return outOfRange("/coordinates", maxRepoSuites, "A repository has at most 64 suites.")
	}
	return nil
}

type createdSlot struct{}

// createdSuites are the repositories a transaction attempt created a suite in. They rewind with a savepoint (meta.Rewindable).
type createdSuites struct{ repos map[int64]bool }

// Checkpoint implements meta.Rewindable.
func (c *createdSuites) Checkpoint() func() {
	saved := maps.Clone(c.repos)
	return func() { c.repos = saved }
}

// created records that tx created a suite of the repository, whose suites holdSuiteCount then counts before the commit.
func (g *group) created(tx meta.Tx, repoID int64) {
	c, _ := tx.Value(createdSlot{}).(*createdSuites)
	if c == nil {
		c = &createdSuites{repos: map[int64]bool{}}
		tx.SetValue(createdSlot{}, c)
	}
	c.repos[repoID] = true
	g.raiser().GoesBy(tx, repoID)
}

// holdSuiteCount holds a transaction that created a suite of the repository to the bound of suites, one such transaction after the other:
// the lock lasts to the end of the transaction, so the count, a later statement, sees every suite committed before it. A restore's replay
// holds its entries to the bounds itself (beyondBounds).
func (g *group) holdSuiteCount(ctx context.Context, tx meta.Tx, repoID int64) error {
	c, _ := tx.Value(createdSlot{}).(*createdSuites)
	if g.o.Replay || c == nil || !c.repos[repoID] {
		return nil
	}
	if err := cluster.LockRepositoryKey(ctx, tx, cluster.LockDebCoordinates, repoID, true); err != nil {
		return err
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	return checkSuiteCount(ctx, qs, repoID)
}

// Removed runs for the removal of an item of a local repository: change_seq of the file's suites rises, and with purge the rows go
// (the coordinates with them, by the foreign key). The rows of a file in the trash can stay, so a restore needs no rebuild of them. The
// item store deleted the item of a permanent removal before the hook ran, so the path and the digest come from the event.
func (s localStore) Removed(ctx context.Context, tx meta.Tx, repoID, itemID int64, path string, sha256 [32]byte, purge bool) (rows.RemovedFile, bool, error) {
	var out rows.RemovedFile
	qs, err := txQueries(tx)
	if err != nil {
		return out, false, err
	}
	list, err := qs.DebBinaryRow(ctx, q.DebBinaryRowParams{ItemID: itemID, RepoID: repoID})
	if err != nil || len(list) == 0 {
		return out, false, err
	}
	b := list[0]
	return s.leaveRow(ctx, tx, qs, repoID, b.IndexBytes, purge, rows.RemovedFile{
		ItemID: itemID, Path: path, SHA256: sha256, Package: b.Package, Version: b.Version, Architecture: b.Architecture,
	})
}

// Restored runs for an item restored from the trash can: change_seq of the file's suites is raised, so the next build lists it again.
func (s localStore) Restored(ctx context.Context, tx meta.Tx, repoID, itemID int64) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	list, err := qs.DebBinaryRow(ctx, q.DebBinaryRowParams{ItemID: itemID, RepoID: repoID})
	if err != nil || len(list) == 0 {
		return false, err
	}
	cs, err := qs.DebCoordinatesOf(ctx, itemID)
	if err != nil {
		return false, err
	}
	suites := suitesOf(toCoords(cs))
	s.raise(tx, repoID, suites, len(suites) > 0, nil)
	return true, nil
}

// RewriteDependencies writes the dependency rows of a version again from its live files (R-API-086).
func (s localStore) RewriteDependencies(ctx context.Context, tx meta.Tx, versionID int64) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	return rewriteDependencies(ctx, qs, versionID)
}

// leaveRow raises the suites of a file that leaves whose indexes can list it, read once its row is locked, deletes its rows for a
// permanent removal, taking them from the sums of the indexes, and counts the files of its version that remain.
func (s localStore) leaveRow(ctx context.Context, tx meta.Tx, qs *q.Queries, repoID, bytes int64, purge bool, out rows.RemovedFile) (rows.RemovedFile, bool, error) {
	itemID := out.ItemID
	if err := qs.DebLockBinary(ctx, itemID); err != nil {
		return out, false, err
	}
	list, err := qs.DebLeavingCoordinates(ctx, itemID)
	if err != nil {
		return out, false, err
	}
	var cs, listed []rows.Coordinate
	for _, c := range list {
		at := rows.Coordinate{Suite: c.Suite, Component: c.Component}
		cs = append(cs, at)
		if c.Listed {
			listed = append(listed, at)
		}
	}
	out.Suites = suitesOf(listed)
	s.raise(tx, repoID, out.Suites, len(out.Suites) > 0, nil)
	s.raiser().Left(tx, repoID, out.Suites)
	if purge {
		n, err := qs.DebDeleteBinary(ctx, itemID)
		if err != nil {
			return out, false, err
		}
		if n == 1 {
			s.count(tx, repoID, out.Architecture, bytes, cs, true)
		}
	}
	left, err := qs.DebVersionFiles(ctx, q.DebVersionFilesParams{RepoID: repoID, Package: out.Package, Version: out.Version, ExceptItem: itemID})
	if err != nil {
		return out, false, err
	}
	out.VersionFiles = int(left)
	return out, true, nil
}

// Binary reads the row of the live package file at a canonical path; found is false for a path that holds none.
func (s localStore) Binary(ctx context.Context, repoID int64, path string) (rows.Binary, bool, error) {
	var out rows.Binary
	found := false
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.DebBinaryByPath(ctx, q.DebBinaryByPathParams{RepoID: repoID, Path: path})
		if err != nil || len(list) == 0 {
			return err
		}
		out, found = binaryOf(q.DebBinaryByItemRow(list[0])), true
		cs, err := qs.DebCoordinatesOf(ctx, out.ItemID)
		out.Coordinates = toCoords(cs)
		return err
	})
	return out, found, err
}

// BinaryOf reads the row stored for a package, version and architecture, a file in the trash can included; found is false when there is
// none. It reads in tx when there is one.
func (s localStore) BinaryOf(ctx context.Context, tx meta.Tx, repoID int64, pkg, version, architecture string) (rows.Binary, bool, error) {
	var out rows.Binary
	found := false
	err := s.read(ctx, tx, func(qs *q.Queries) error {
		list, err := qs.DebBinaryOf(ctx, q.DebBinaryOfParams{RepoID: repoID, Package: pkg, Version: version, Architecture: architecture})
		if err != nil || len(list) == 0 {
			return err
		}
		out, found = binaryOf(q.DebBinaryByItemRow(list[0])), true
		cs, err := qs.DebCoordinatesOf(ctx, out.ItemID)
		out.Coordinates = toCoords(cs)
		return err
	})
	return out, found, err
}

// CopyFiles lists the live files of a version of a local or a remote repository with their rows, the closure of a copy (R-STOR-019,
// Q-DEB-158).
func (s localStore) CopyFiles(ctx context.Context, repoID int64, pkg, version string) ([]rows.CopyFile, error) {
	var out []rows.CopyFile
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.DebCopyFiles(ctx, q.DebCopyFilesParams{RepoID: repoID, Name: pkg, Version: version})
		for _, r := range list {
			out = append(out, rows.CopyFile{
				Path: r.Path, SHA256: sum32(r.Sha256), Described: r.Described, Package: r.Package, Version: r.Version, Architecture: r.Architecture,
				Source: r.Source,
			})
		}
		return err
	})
	return out, err
}

// CopySource reads, in tx, the row of a package file of a local or a remote repository by its item with the coordinates it is listed in
// there, for a copy (Q-DEB-158).
func (s localStore) CopySource(ctx context.Context, tx meta.Tx, repoID, itemID int64) (rows.Binary, bool, error) {
	var out rows.Binary
	found := false
	err := s.read(ctx, tx, func(qs *q.Queries) error {
		list, err := qs.DebBinaryByItem(ctx, q.DebBinaryByItemParams{ItemID: itemID, RepoID: repoID})
		if err != nil || len(list) == 0 || list[0].Trashed {
			return err
		}
		out, found = binaryOf(list[0]), true
		cs, err := qs.DebCopyCoordinates(ctx, itemID)
		for _, c := range cs {
			out.Coordinates = append(out.Coordinates, rows.Coordinate{Suite: c.Suite, Component: c.Component})
		}
		return err
	})
	return out, found, err
}
