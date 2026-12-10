package report

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// The stored grade of each package (api-and-ui.md Q-UI-373): the job vuln-grade grades the newest version of every package row whose
// pair package_grade_due holds, in its repository, by the rule of the list's grades (R-VULN-038, R-VULN-039), and stores the rank and the
// version on the row. The package list sorts by it on the server; the grade each row shows is still the one its request computes.

// GradeBatch is how many pairs of package_grade_due one round of the job grades: one read of the newest versions per format and the
// statements of a page of the list's grades.
const GradeBatch = 500

// NewestReader reads the newest version of package rows by the list's rule (*view.Service implements it).
type NewestReader interface {
	NewestOf(ctx context.Context, sc view.Scope, format string, pkgs []view.PackageKey) ([]view.Newest, error)
}

// GradeRun is what the job needs of the job framework's handle (*jobs.Run implements it).
type GradeRun interface {
	SaveProgress(ctx context.Context, done, total int64, unit jobs.Unit) error
	SetResult(v any) error
}

// RunGrades is the handler of vuln-grade: it grades the pairs of package_grade_due in rounds of GradeBatch until the table is empty or a
// round finds fewer, and reports whether pairs are left (appended while it ran), so that the caller wakes the job again. With the
// scanning off every pair stores no grade: the list shows none, and the table does not grow while nobody grades.
func (s *Service) RunGrades(ctx context.Context, run GradeRun, newest NewestReader) (left bool, err error) {
	var graded, rows int64
	for {
		if err := ctx.Err(); err != nil {
			return false, context.Cause(ctx)
		}
		due, err := s.st.GradesDue(ctx, GradeBatch)
		if err != nil {
			return false, err
		}
		if len(due) == 0 {
			break
		}
		stored, err := s.gradeRound(ctx, newest, due)
		if err != nil {
			return false, err
		}
		ids := make([]int64, len(due))
		for i, d := range due {
			ids[i] = d.ID
		}
		if err := s.st.StoreGrades(ctx, ids, stored); err != nil {
			return false, err
		}
		rows += int64(len(due))
		for _, g := range stored {
			if g.Rank != 0 {
				graded++
			}
		}
		if err := run.SaveProgress(ctx, rows, rows, jobs.UnitPackages); err != nil {
			return false, err
		}
		if len(due) < GradeBatch {
			break
		}
	}
	if left, err = s.st.GradesDueLeft(ctx); err != nil {
		return false, err
	}
	return left, run.SetResult(map[string]int64{"pairs": rows, "graded": graded})
}

// gradeRound grades the package rows of one round's pairs: each row once, by its repository's format; a row of a repository that is gone
// or virtual stores nothing, and a row without a version stores no grade.
func (s *Service) gradeRound(ctx context.Context, newest NewestReader, due []store.GradeDue) ([]store.StoredGrade, error) {
	type rowKey = view.PackageKey
	byFormat := map[string][]rowKey{}
	var formats []string
	seen := map[rowKey]bool{}
	for _, d := range due {
		k := rowKey{RepoID: d.RepoID, Name: d.Name}
		if d.Format == "" || seen[k] {
			continue
		}
		seen[k] = true
		if _, ok := byFormat[d.Format]; !ok {
			formats = append(formats, d.Format)
		}
		byFormat[d.Format] = append(byFormat[d.Format], k)
	}
	out := make([]store.StoredGrade, 0, len(seen))
	if len(seen) == 0 {
		return out, nil
	}
	sn, err := s.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	vsc := view.SystemScope(sn.Topo)
	sc := Scope{Scope: store.Scope{Whole: sn.Topo.Physical()}, snap: sn, Readable: sn.Topo.Physical(), virtual: map[int64]bool{}}
	for _, format := range formats {
		keys := byFormat[format]
		ranks := map[rowKey]store.StoredGrade{}
		if s.cfg.Enabled {
			if ranks, err = s.gradeRows(ctx, sc, vsc, newest, format, keys); err != nil {
				return nil, err
			}
		}
		for _, k := range keys {
			g, ok := ranks[k]
			if !ok {
				g = store.StoredGrade{RepoID: k.RepoID, Name: k.Name}
			}
			out = append(out, g)
		}
	}
	return out, nil
}

// gradeRows grades the newest version of each package row of one format in its repository.
func (s *Service) gradeRows(ctx context.Context, sc Scope, vsc view.Scope, newest NewestReader, format string, keys []view.PackageKey) (
	map[view.PackageKey]store.StoredGrade, error,
) {
	out := map[view.PackageKey]store.StoredGrade{}
	latest, err := newest.NewestOf(ctx, vsc, format, keys)
	if err != nil || len(latest) == 0 {
		return out, err
	}
	holders := make([]store.Candidate, 0, len(latest))
	var repos []int64
	for _, n := range latest {
		holders = append(holders, store.Candidate{RepoID: n.RepoID, Package: n.Name, Version: n.Version})
		if !slices.Contains(repos, n.RepoID) {
			repos = append(repos, n.RepoID)
		}
	}
	f := store.Filter{Repos: repos, HasRepos: true, Formats: []string{format}, Statuses: vuln.OpenStatuses()}
	err = s.eachGrade(ctx, sc, format, holders, f, func(k holderKey, g VersionGrade) {
		key := view.PackageKey{RepoID: k.repo, Name: k.Name}
		out[key] = store.StoredGrade{RepoID: k.repo, Name: k.Name, Rank: g.Rank(), Version: k.Version}
	})
	return out, err
}
