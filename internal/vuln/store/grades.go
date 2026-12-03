package store

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The stored grade of each package (api-and-ui.md Q-UI-373, migration 00194): the work of the job vuln-grade, which the triggers of
// the findings, the image scans and the versions append to package_grade_due, and the rank and version it writes to the package row.

// GradeDue is a pair of package_grade_due: a package row whose grade may have changed. Format is the repository's, "" for a repository
// that is gone.
type GradeDue struct {
	ID     int64
	RepoID int64
	Name   string
	Format string
}

// StoredGrade is what the job writes to a package row: the rank of R-VULN-038 of the grade of its newest version (0 for none) and that
// version ("" for none).
type StoredGrade struct {
	RepoID  int64
	Name    string
	Rank    int64
	Version string
}

// GradesDue reads the oldest pairs of package_grade_due, at most max.
func (a *API) GradesDue(ctx context.Context, max int) ([]GradeDue, error) {
	var rows []q.PackageGradeDueRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).PackageGradeDue(ctx, rows32(max))
		return err
	})
	out := make([]GradeDue, 0, len(rows))
	for _, r := range rows {
		out = append(out, GradeDue{ID: r.ID, RepoID: r.RepoID, Name: r.Name, Format: r.Format})
	}
	return out, err
}

// StoreGrades writes the grades and deletes the pairs they answer, in one transaction: a failure leaves the pairs for the next run.
func (a *API) StoreGrades(ctx context.Context, done []int64, grades []StoredGrade) error {
	p := q.SetPackageGradesParams{
		RepoIds: make([]int64, len(grades)), Names: make([]string, len(grades)), Ranks: make([]int64, len(grades)),
		Versions: make([]string, len(grades)),
	}
	for i, g := range grades {
		p.RepoIds[i], p.Names[i], p.Ranks[i], p.Versions[i] = g.RepoID, g.Name, g.Rank, g.Version
	}
	return a.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if len(grades) > 0 {
			if err := qs.SetPackageGrades(ctx, p); err != nil {
				return err
			}
		}
		return qs.DeletePackageGradeDue(ctx, nid(done))
	})
}

// GradesDueLeft says whether package_grade_due holds a pair.
func (a *API) GradesDueLeft(ctx context.Context) (bool, error) {
	var due bool
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		due, err = q.New(db).PackageGradeDueLeft(ctx)
		return err
	})
	return due, err
}

// MarkGradesDue appends every package of the formats to package_grade_due in the caller's transaction, of one repository when repoID
// is not 0, and returns how many: what an evaluation changes without writing a finding (a package that becomes checked) is graded again.
func MarkGradesDue(ctx context.Context, tx meta.Tx, formats []string, repoID int64) (int64, error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	return qs.MarkPackageGradesDue(ctx, q.MarkPackageGradesDueParams{Formats: nn(formats), RepoID: repoID})
}
