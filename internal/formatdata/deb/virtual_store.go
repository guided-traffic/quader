package deb

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// virtualStore is the group of the data port that reads and records the inputs of a virtual repository's builds (R-DEB-025, R-DEB-026).
type virtualStore struct{ *group }

// VirtualInputs reads, in the build's snapshot, the suites of a virtual repository with their generations and the published generations
// of its local members. tx must be new: the isolation level is set here.
func (s virtualStore) VirtualInputs(ctx context.Context, tx meta.Tx, repoID int64, localMembers []int64) (rows.VirtualInputs, error) {
	var out rows.VirtualInputs
	if err := indexjob.Snapshot(ctx, tx); err != nil {
		return out, err
	}
	qs, err := txQueries(tx)
	if err != nil {
		return out, err
	}
	now, err := qs.DebDatabaseNow(ctx)
	if err != nil {
		return out, err
	}
	out.Now = time.UnixMicro(now).UTC()
	holds, err := indexjob.ReadHolds(ctx, tx, repoID)
	if err != nil {
		return out, err
	}
	suites, err := qs.DebVirtualSuiteRows(ctx, repoID)
	if err != nil {
		return out, err
	}
	names := make([]string, 0, len(suites))
	for _, r := range suites {
		names = append(names, r.Suite)
	}
	gens, err := qs.DebGenerationsOf(ctx, q.DebGenerationsOfParams{RepoID: repoID, Suites: names})
	if err != nil {
		return out, err
	}
	for _, r := range suites {
		vs := rows.VirtualSuite{Suite: rows.Suite{
			RepoID: repoID, Suite: r.Suite, ChangeSeq: r.ChangeSeq, BuiltSeq: r.BuiltSeq, Generation: r.Generation, State: r.State,
			ReleaseDate: indexjob.MicrosTime(r.ReleaseUs), CheckedAt: indexjob.MicrosTime(r.CheckedUs), Inputs: r.Inputs, Hold: holds[r.Suite],
		}}
		for _, g := range gens {
			if g.Suite != r.Suite {
				continue
			}
			files := map[string]string{}
			if err := json.Unmarshal(g.Files, &files); err != nil {
				return out, err
			}
			vs.Generations = append(vs.Generations, rows.GenerationRow{Generation: g.Generation, SupersededAt: indexjob.MicrosTime(g.SupersededUs), Files: files})
		}
		out.Suites = append(out.Suites, vs)
	}
	out.Locals = map[int64][]rows.LocalSuite{}
	if len(localMembers) == 0 {
		return out, nil
	}
	locals, err := qs.DebLocalMemberSuites(ctx, localMembers)
	if err != nil {
		return out, err
	}
	for _, l := range locals {
		files := map[string]string{}
		if err := json.Unmarshal(l.Files, &files); err != nil {
			return out, err
		}
		out.Locals[l.RepoID] = append(out.Locals[l.RepoID], rows.LocalSuite{Suite: l.Suite, Generation: l.Generation, Date: indexjob.MicrosTime(l.ReleaseUs), Files: files, Withheld: l.Withheld})
	}
	return out, nil
}

// EnsureSuites creates the suite rows of a virtual repository that it does not have.
func (s virtualStore) EnsureSuites(ctx context.Context, repoID int64, suites []string) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		for _, suite := range suites {
			if _, err := qs.DebEnsureSuite(ctx, q.DebEnsureSuiteParams{RepoID: repoID, Suite: suite}); err != nil {
				return err
			}
		}
		return nil
	})
}

// RecordCheck records that a build checked its members without a change: the inputs it compared and the time (R-DEB-026).
func (s virtualStore) RecordCheck(ctx context.Context, tx meta.Tx, repoID int64, suite string, inputs json.RawMessage, at time.Time) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	return qs.DebRecordCheck(ctx, q.DebRecordCheckParams{RepoID: repoID, Suite: suite, Inputs: inputs, CheckedUnix: at.UTC().Unix()})
}

// HeldLive answers, for each file, whether the remote member still holds it: a live file at its path with its SHA-256 (R-DEB-025,
// Q-REPO-494).
func (s virtualStore) HeldLive(ctx context.Context, memberID int64, files []rows.HeldFile) ([]bool, error) {
	out := make([]bool, len(files))
	if len(files) == 0 {
		return out, nil
	}
	paths, sums := heldArgs(files)
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		ords, err := qs.DebVirtualHeldLive(ctx, q.DebVirtualHeldLiveParams{Paths: paths, Sha256s: sums, RepoID: memberID})
		for _, o := range ords {
			if o >= 1 && o <= int64(len(out)) {
				out[o-1] = true
			}
		}
		return err
	})
	return out, err
}

// heldArgs are the paths and the digests of held files as the queries take them, one of each per file.
func heldArgs(files []rows.HeldFile) (paths []string, sums [][]byte) {
	paths, sums = make([]string, 0, len(files)), make([][]byte, 0, len(files))
	for _, f := range files {
		b, err := hex.DecodeString(f.SHA256)
		if err != nil {
			b = nil // no file has it
		}
		paths, sums = append(paths, f.Path), append(sums, b)
	}
	return paths, sums
}

// RecordHeld implements the port. It shares the lock of the member's coordinates, as a fill does, so that no parse writes the same records
// at the same time.
func (s virtualStore) RecordHeld(ctx context.Context, memberID int64, suite, component string, files []rows.HeldFile) error {
	for part := range slices.Chunk(files, recordedPage) {
		paths, sums := heldArgs(part)
		if err := s.readTx(ctx, nil, func(tx meta.Tx, qs *q.Queries) error {
			if err := cluster.LockRepositoryKey(ctx, tx, cluster.LockDebCoordinates, memberID, false); err != nil {
				return err
			}
			_, err := qs.DebRecordHeldCoordinates(ctx, q.DebRecordHeldCoordinatesParams{RepoID: memberID, Paths: paths, Sha256s: sums, Suite: suite, Component: component})
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// RecordedCandidates reads a page of the package files a remote member holds that an index of the suite and component listed when the
// member cached them, of the architectures given (R-DEB-025, Q-DEB-13).
func (s virtualStore) RecordedCandidates(ctx context.Context, memberID int64, suite, component string, architectures []string, after int64, limit int) ([]rows.RecordedCandidate, error) {
	var out []rows.RecordedCandidate
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.DebVirtualRecordedCandidates(ctx, q.DebVirtualRecordedCandidatesParams{
			RepoID: memberID, Suite: suite, Component: component, Architectures: architectures, After: after,
			RowLimit: int32(min(limit, 1<<20)), //nolint:gosec // bounded above
		})
		for _, r := range list {
			out = append(out, rows.RecordedCandidate{ItemID: r.ItemID, Package: r.Package, Version: r.Version, Architecture: r.Architecture})
		}
		return err
	})
	return out, err
}

// RecordedFiles reads the paragraphs of a remote member's recorded package files by item id, in item order (R-DEB-025).
func (s virtualStore) RecordedFiles(ctx context.Context, memberID int64, itemIDs []int64) ([]rows.RecordedFile, error) {
	var out []rows.RecordedFile
	if len(itemIDs) == 0 {
		return nil, nil
	}
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.DebVirtualRecordedFiles(ctx, q.DebVirtualRecordedFilesParams{RepoID: memberID, ItemIds: itemIDs})
		for _, r := range list {
			out = append(out, rows.RecordedFile{ItemID: r.ItemID, Path: r.Path, Control: r.Control, Size: r.Size, MD5: r.Md5, SHA256: r.Sha256})
		}
		return err
	})
	return out, err
}

// CacheState is the count of a remote member's live package files and the highest id among them, as "<count>:<id>" (Q-DEB-148); an
// index stored by hash is not counted.
func (s virtualStore) CacheState(ctx context.Context, memberID int64) (string, error) {
	var out string
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		st, err := qs.DebVirtualCacheState(ctx, memberID)
		out = strconv.FormatInt(st.Files, 10) + ":" + strconv.FormatInt(st.LastID, 10)
		return err
	})
	return out, err
}

// ClaimsFingerprint is a digest of the claim revisions of the Debian repositories.
func (s virtualStore) ClaimsFingerprint(ctx context.Context) (string, error) {
	var out string
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		var err error
		out, err = qs.DebClaimsFingerprint(ctx)
		return err
	})
	return out, err
}
