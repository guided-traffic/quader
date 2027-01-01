package deb

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// buildStore is the group of the data port that reads and writes the suites and generations of the index builds (R-DEB-010 to R-DEB-014).
type buildStore struct{ *group }

func suiteOf(repoID int64, suite string, change, built, generation int64, releaseUS, publishedUS int64, state, reason string, signedBy []string) rows.Suite {
	s := rows.Suite{
		RepoID: repoID, Suite: suite, ChangeSeq: change, BuiltSeq: built, Generation: generation,
		ReleaseDate: indexjob.MicrosTime(releaseUS), PublishedAt: indexjob.MicrosTime(publishedUS), State: state, Reason: reason, SignedBy: signedBy,
	}
	s.State = indexjob.StateOf(state, change, built)
	return s
}

// Suites lists the suites of a repository with their state: the index state read of R-DEB-014.
func (s buildStore) Suites(ctx context.Context, repoID int64) ([]rows.Suite, error) {
	var out []rows.Suite
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.DebSuiteStates(ctx, repoID)
		if err != nil {
			return err
		}
		out = out[:0]
		for _, r := range list {
			st := suiteOf(repoID, r.Suite, r.ChangeSeq, r.BuiltSeq, r.Generation, r.ReleaseUs, r.PublishedUs, r.State, r.Reason, r.SignedBy)
			st.MergedDates = mergedDates(r.Inputs)
			st.Components = r.Components
			out = append(out, st)
		}
		return nil
	})
	return out, err
}

func (s buildStore) suite(ctx context.Context, repoID int64, suite string) (rows.Suite, bool, error) {
	var out rows.Suite
	found := false
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.DebSuiteState(ctx, q.DebSuiteStateParams{RepoID: repoID, Suite: suite})
		if err != nil || len(list) == 0 {
			found = false
			return err
		}
		r := list[0]
		out, found = suiteOf(repoID, suite, r.ChangeSeq, r.BuiltSeq, r.Generation, r.ReleaseUs, r.PublishedUs, r.State, r.Reason, r.SignedBy), true
		return nil
	})
	return out, found, err
}

// WaitPublished returns the suite once its built_seq has reached seq, or with the state it has reached when no build can bring seq before
// maxWait has passed: the waitFor of R-DEB-014 on the shared frame, which says when a wait ends (indexjob.Wait).
func (s buildStore) WaitPublished(ctx context.Context, repoID int64, suite string, seq int64, maxWait time.Duration) (rows.Suite, bool, error) {
	return indexjob.Wait(ctx, func(ctx context.Context) (rows.Suite, bool, error) { return s.suite(ctx, repoID, suite) },
		func(s rows.Suite) (change, built int64, state string) { return s.ChangeSeq, s.BuiltSeq, s.State },
		indexjob.BuildDue(s.o.DB, repoID), seq, maxWait)
}

// DueSuites names the suites a build is for: those whose change_seq exceeds their built_seq, every suite when full (R-DEB-010).
func (s buildStore) DueSuites(ctx context.Context, repoID int64, full bool) ([]string, error) {
	var out []string
	err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.DebDueSuites(ctx, q.DebDueSuitesParams{RepoID: repoID, Every: full})
		return err
	})
	return out, err
}

// SuiteInputs reads, in the build's snapshot tx, one suite with its published generations and the keys of the files it lists, never their
// control data (R-DEB-010). due is false for a suite another build published meanwhile. tx must be new: the isolation level is set here.
func (s buildStore) SuiteInputs(ctx context.Context, tx meta.Tx, repoID int64, suite string, full bool) (rows.BuildSuite, bool, error) {
	var out rows.BuildSuite
	if err := indexjob.Snapshot(ctx, tx); err != nil {
		return out, false, err
	}
	qs, err := txQueries(tx)
	if err != nil {
		return out, false, err
	}
	now, err := qs.DebDatabaseNow(ctx)
	if err != nil {
		return out, false, err
	}
	out.Now = time.UnixMicro(now).UTC()
	holds, err := indexjob.ReadHolds(ctx, tx, repoID)
	if err != nil {
		return out, false, err
	}
	due, err := qs.DebBuildSuite(ctx, q.DebBuildSuiteParams{RepoID: repoID, Suite: suite, Every: full})
	if err != nil || len(due) == 0 {
		return out, false, err
	}
	d := due[0]
	out.Suite = rows.Suite{
		RepoID: repoID, Suite: suite, ChangeSeq: d.ChangeSeq, BuiltSeq: d.BuiltSeq, Generation: d.Generation,
		ReleaseDate: indexjob.MicrosTime(d.ReleaseUs), DirtySince: indexjob.MicrosTime(d.DirtyUs), Hold: holds[suite],
	}
	gens, err := qs.DebGenerationsOf(ctx, q.DebGenerationsOfParams{RepoID: repoID, Suites: []string{suite}})
	if err != nil {
		return out, false, err
	}
	for _, g := range gens {
		files := map[string]string{}
		if err := json.Unmarshal(g.Files, &files); err != nil {
			return out, false, err
		}
		out.Generations = append(out.Generations, rows.GenerationRow{Generation: g.Generation, SupersededAt: indexjob.MicrosTime(g.SupersededUs), Files: files})
	}
	keys, err := qs.DebBuildKeys(ctx, q.DebBuildKeysParams{RepoID: repoID, Suite: suite})
	if err != nil {
		return out, false, err
	}
	out.Keys = make([]rows.IndexKey, len(keys))
	for i, k := range keys {
		out.Keys[i] = rows.IndexKey{
			ItemID: k.ItemID, Component: k.Component, Architecture: k.Architecture, Package: k.Package, Version: k.Version,
			Filename: k.Filename, Bytes: k.IndexBytes,
		}
	}
	return out, true, nil
}

// IndexEntries reads the paragraphs of the files among items that are live, by item id (R-DEB-010): one batch, in a statement of its own.
func (s buildStore) IndexEntries(ctx context.Context, repoID int64, items []int64) (map[int64]rows.IndexEntry, error) {
	var out map[int64]rows.IndexEntry
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.DebBuildEntries(ctx, q.DebBuildEntriesParams{RepoID: repoID, Items: items})
		out = make(map[int64]rows.IndexEntry, len(list))
		for _, e := range list {
			out[e.ItemID] = rows.IndexEntry{
				Architecture: e.Architecture, Package: e.Package, Version: e.Version, Control: e.Control,
				Filename: e.Filename, Size: e.Size, MD5: e.Md5, SHA256: e.Sha256,
			}
		}
		return err
	})
	return out, err
}

// RecordGeneration writes a build's own rows in the publication's transaction (R-DEB-010). applied is false when a newer build has
// published already. A suite it drops keeps its row while a file in the trash can names it (R-DEB-014).
func (s buildStore) RecordGeneration(ctx context.Context, tx meta.Tx, in rows.GenerationRecord) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	if in.Drop {
		n, err := qs.DebDropSuite(ctx, q.DebDropSuiteParams{RepoID: in.RepoID, Suite: in.Suite, ReadSeq: in.ReadSeq})
		if err != nil || n > 0 {
			return true, err
		}
		return true, qs.DebRestSuite(ctx, q.DebRestSuiteParams{RepoID: in.RepoID, Suite: in.Suite, ReadSeq: in.ReadSeq})
	}
	n, err := qs.DebApplyGeneration(ctx, q.DebApplyGenerationParams{
		RepoID: in.RepoID, Suite: in.Suite, ReadSeq: in.ReadSeq, Generation: in.Generation,
		ReleaseUnix: in.ReleaseDate.UTC().Unix(), PrevGeneration: in.PrevGeneration, EverySuite: in.Full, Inputs: in.Inputs,
	})
	if err != nil || n == 0 {
		return false, err
	}
	files, err := json.Marshal(in.Files)
	if err != nil {
		return false, err
	}
	signed := slices.Clone(in.SignedBy)
	if signed == nil {
		signed = []string{}
	}
	if err := qs.DebInsertGeneration(ctx, q.DebInsertGenerationParams{
		RepoID: in.RepoID, Suite: in.Suite, Generation: in.Generation, BuiltSeq: in.ReadSeq, Files: files, SignedBy: signed,
	}); err != nil {
		return false, err
	}
	if err := qs.DebSupersedeGenerations(ctx, q.DebSupersedeGenerationsParams{RepoID: in.RepoID, Suite: in.Suite, Generation: in.Generation}); err != nil {
		return false, err
	}
	if len(in.DropGenerations) > 0 {
		if err := qs.DebDeleteGenerations(ctx, q.DebDeleteGenerationsParams{RepoID: in.RepoID, Suite: in.Suite, Generations: in.DropGenerations}); err != nil {
			return false, err
		}
	}
	return true, nil
}

// FailBuild records that a build published nothing for a suite: the generation stays, the state says why (R-DEB-010).
func (s buildStore) FailBuild(ctx context.Context, in rows.BuildFailure) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		if err := qs.DebFailSuite(ctx, q.DebFailSuiteParams{RepoID: in.RepoID, Suite: in.Suite, ReadSeq: in.ReadSeq, Reason: in.Reason}); err != nil {
			return err
		}
		return indexjob.Failed(ctx, tx, in.RepoID, in.Suite, in.Reason)
	})
}
