package deb

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// suiteArchitectures are the architectures suites list: the configured ones, which every suite of the repository lists, and those of
// each suite's files (R-DEB-009).
type suiteArchitectures struct {
	configured []string
	files      map[string][]string
}

// with is the number of architectures the suite lists once a file of the architecture is in it.
func (a suiteArchitectures) with(suite, architecture string) int {
	n := len(a.configured)
	files := a.files[suite]
	if architecture != index.All && !slices.Contains(files, architecture) {
		files = append(slices.Clone(files), architecture)
	}
	for _, f := range files {
		if !slices.Contains(a.configured, f) {
			n++
		}
	}
	return n
}

// architecturesOf reads what the suites of a local repository list.
func architecturesOf(ctx context.Context, qs *q.Queries, repoID int64, suites []string) (suiteArchitectures, error) {
	out := suiteArchitectures{configured: index.DefaultArchitectures(), files: map[string][]string{}}
	docs, err := qs.DebConfiguredArchitectures(ctx, repoID)
	if err != nil {
		return out, err
	}
	for _, d := range docs {
		var set []string
		if json.Unmarshal(d, &set) == nil && set != nil { // a document the service did not write yields the defaults
			out.configured = set
		}
	}
	rs, err := qs.DebSuiteArchitectures(ctx, q.DebSuiteArchitecturesParams{RepoID: repoID, Suites: suites})
	if err != nil {
		return out, err
	}
	for _, r := range rs {
		out.files[r.Suite] = append(out.files[r.Suite], r.Architecture)
	}
	return out, nil
}

// architecturesFit refuses the write of tx that gave one of the suites more architectures than its Release may list (R-DEB-009). It runs
// in the pre-commit step, which holds the suites, so two writes that each bring an architecture are counted together.
func architecturesFit(ctx context.Context, qs *q.Queries, repoID int64, suites []string, pointer string) error {
	if len(suites) == 0 {
		return nil
	}
	archs, err := architecturesOf(ctx, qs, repoID, suites)
	if err != nil {
		return err
	}
	for _, s := range suites {
		if archs.with(s, index.All) > index.MaxArchitectures {
			return outOfRange(pointer, index.MaxArchitectures, "A suite has at most 32 architectures.")
		}
	}
	return nil
}

// IndexSettingsChanged raises every suite of a local repository whose settings give other indexes from now on, in tx, so the next build
// publishes them (R-DEB-008), and refuses architectures that a suite cannot list beside those of its files (R-DEB-009).
func (s localStore) IndexSettingsChanged(ctx context.Context, tx meta.Tx, repoID int64) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	suites, err := qs.DebSuitesOf(ctx, repoID)
	if err != nil || len(suites) == 0 {
		return err
	}
	s.raise(tx, repoID, suites, true, func(ctx context.Context, qs *q.Queries, _ map[string]rows.SuiteSeq) error {
		return architecturesFit(ctx, qs, repoID, suites, "/deb/architectures")
	})
	return nil
}
